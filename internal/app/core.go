package app

import (
	"context"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"arilo/internal/capture"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// selfBundleID attributes items created or edited in Arilo itself.
const selfBundleID = "com.arilo.app"

// core is what Arilo does apart from its windows: it records copies,
// pastes items back, and keeps the history within its limit. Its methods
// are safe from any goroutine; it tells the interface of changes through
// onChange, on the main thread.
type core struct {
	st      *store.Store
	set     *settings.File
	cls     capture.Classifier
	watcher capture.Watcher
	selfPID int

	mu   sync.Mutex
	apps map[string]store.App

	pausedUntil atomic.Int64 // Unix ms; 0 is not paused, -1 is until resumed

	ocr  chan int64
	link chan int64

	// Set by the interface before start.
	onChange func() // the history or pinboards changed
	onCopied func() // a copy was recorded: animate the menu bar icon
	// onRecorded hears the item each copy made or brought to the front,
	// on the main thread, as Arilo Stack collects them.
	onRecorded func(id int64)
	sound      func(n string) // play "Copy" or "Paste"
}

func newCore(st *store.Store, set *settings.File) *core {
	c := &core{
		st:      st,
		set:     set,
		selfPID: macos.SelfPID(),
		apps:    map[string]store.App{},
		ocr:     make(chan int64, 256),
		link:    make(chan int64, 256),
	}
	c.cls.FileIcon = func(path string, px int) ([]byte, error) { return fileIcon(path, px) }
	if apps, err := st.Apps(context.Background()); err == nil {
		c.apps = apps
	}
	return c
}

func (c *core) start() {
	c.watcher.OnCopy = c.record
	c.watcher.Start()
	go c.ocrWorker()
	go c.linkWorker()
	go func() {
		c.prune()
		for range time.Tick(time.Hour) {
			c.prune()
		}
	}()
}

func (c *core) changed() {
	if c.onChange != nil {
		mygo.RunOnMain(c.onChange)
	}
}

// Paused reports whether recording is paused, and until when (zero for
// until resumed).
func (c *core) paused() (bool, time.Time) {
	u := c.pausedUntil.Load()
	switch {
	case u == 0:
		return false, time.Time{}
	case u < 0:
		return true, time.Time{}
	case time.Now().UnixMilli() >= u:
		c.pausedUntil.CompareAndSwap(u, 0)
		return false, time.Time{}
	}
	return true, time.UnixMilli(u)
}

// pause stops recording for d, or until resumed when d is 0.
func (c *core) pause(d time.Duration) {
	if d == 0 {
		c.pausedUntil.Store(-1)
	} else {
		c.pausedUntil.Store(time.Now().Add(d).UnixMilli())
	}
	c.changed()
}

func (c *core) resume() {
	c.pausedUntil.Store(0)
	c.changed()
}

// record keeps a copy, on the watcher's goroutine.
func (c *core) record(cp capture.Copy) {
	ctx := context.Background()
	if p, _ := c.paused(); p {
		return
	}
	if capture.IsStack(cp.Items) {
		return // the Stack putting its next item back: not a copy
	}
	if id, own := capture.IsOwn(cp.Items); own {
		c.bringToFront(ctx, id, cp.At)
		return
	}
	s := c.set.Get()
	if s.IgnoreConfidential && capture.IsConcealed(cp.Items) {
		return
	}
	if s.IgnoreTransient && capture.IsTransient(cp.Items) {
		return
	}
	appID := ""
	if cp.HasApp {
		if cp.App.PID == c.selfPID {
			appID = selfBundleID
		} else {
			appID = cp.App.BundleID
		}
		if s.IsIgnored(appID) {
			return
		}
	}
	it, data, keep := c.cls.Classify(cp.Items)
	if !keep {
		return
	}
	if cp.HasApp && appID != selfBundleID {
		c.learnApp(ctx, cp.App)
	}
	var id int64
	if old, ok, err := c.st.FindByChecksum(ctx, it.Checksum); err == nil && ok {
		id = old.ID
		if err := c.st.Touch(ctx, old.ID, appID, cp.At); err != nil {
			log.Print("touch: ", err)
		}
	} else {
		it.ListID, it.AppID, it.Created, it.Copied = store.History, appID, cp.At, cp.At
		id, err = c.st.Insert(ctx, it, data)
		if err != nil {
			log.Print("insert: ", err)
			return
		}
		c.enrich(id, it, s)
	}
	if c.onRecorded != nil {
		mygo.RunOnMain(func() { c.onRecorded(id) })
	}
	if c.onCopied != nil {
		mygo.RunOnMain(c.onCopied)
	}
	if s.SoundEffects && c.sound != nil {
		c.sound("Copy")
	}
	c.changed()
}

// enrich queues the slow parts of a new item: recognizing an image's text
// and downloading a link's preview.
func (c *core) enrich(id int64, it store.Item, s settings.Settings) {
	switch {
	case it.Kind == store.KindImage:
		c.queue(c.ocr, id)
	case it.Kind == store.KindLink && s.LinkPreviews:
		c.queue(c.link, id)
	}
}

func (c *core) queue(ch chan int64, id int64) {
	select {
	case ch <- id:
	default: // a burst of copies: these wait for the next launch
	}
}

// bringToFront marks an item copied now, as pasting it does, which brings
// it to the front of the history.
func (c *core) bringToFront(ctx context.Context, id int64, at time.Time) {
	if err := c.st.Touch(ctx, id, "", at); err == nil {
		c.changed()
	}
}

// learnApp records an app's name, icon and color the first time it is the
// source of a copy.
func (c *core) learnApp(ctx context.Context, a macos.App) {
	if a.BundleID == "" {
		return
	}
	c.mu.Lock()
	_, known := c.apps[a.BundleID]
	c.mu.Unlock()
	if known {
		return
	}
	rec := store.App{BundleID: a.BundleID, Name: a.Name, Color: "#8E8E93"}
	if a.Path != "" {
		if icon, err := fileIcon(a.Path, 128); err == nil {
			rec.Icon = icon
			rec.Color = capture.IconColor(icon)
		}
	}
	if err := c.st.PutApp(ctx, rec); err != nil {
		log.Print("app: ", err)
	}
	c.mu.Lock()
	c.apps[a.BundleID] = rec
	c.mu.Unlock()
}

// app returns what Arilo knows of a source app.
func (c *core) app(bundleID string) (store.App, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.apps[bundleID]
	return a, ok
}

func (c *core) prune() {
	cutoff, ok := c.set.Get().KeepHistory.Cutoff(time.Now())
	if !ok {
		return
	}
	if n, err := c.st.PruneHistory(context.Background(), cutoff); err == nil && n > 0 {
		c.changed()
	}
}

// write puts an item on the pasteboard, as text alone when plain, and
// marks the write as Arilo's own; the item comes to the front of the
// history, as a copy does.
func (c *core) write(ctx context.Context, it store.Item, plain bool) error {
	return c.writeAll(ctx, []store.Item{it}, plain)
}

// writeAll puts several items on the pasteboard at once, as a paste of a
// selection: texts joined by lines, as one text; anything else as items
// of the pasteboard each. They come to the front of the history in their
// order, the first newest.
func (c *core) writeAll(ctx context.Context, its []store.Item, plain bool) error {
	if len(its) == 0 {
		return nil
	}
	if err := c.put(ctx, its, plain, capture.TypeItemID); err != nil {
		return err
	}
	now := time.Now()
	for i := len(its) - 1; i >= 0; i-- {
		_ = c.st.Touch(ctx, its[i].ID, "", now.Add(time.Duration(len(its)-1-i)*time.Millisecond))
	}
	c.changed()
	return nil
}

// writeQuiet puts an item on the pasteboard for Arilo Stack: not a copy,
// so the history stays as it is.
func (c *core) writeQuiet(ctx context.Context, it store.Item) error {
	return c.put(ctx, []store.Item{it}, c.set.Get().AlwaysPlain, capture.TypeStack)
}

// textual reports items that paste as text.
func textual(it store.Item) bool {
	return it.Kind == store.KindText || it.Kind == store.KindLink || it.Kind == store.KindColor
}

func (c *core) put(ctx context.Context, its []store.Item, plain bool, mark string) error {
	var items []macos.Item
	allText := true
	for _, it := range its {
		allText = allText && textual(it)
	}
	if len(its) > 1 && allText {
		// A selection of texts pastes as one text, a line each.
		var parts []string
		for _, it := range its {
			data, err := c.st.Data(ctx, it.ID)
			if err != nil {
				return err
			}
			text := it.Text
			if b, ok := firstText(data.Items); ok {
				text = b
			}
			parts = append(parts, text)
		}
		items = []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte(strings.Join(parts, "\n"))}}}}
	} else {
		for _, it := range its {
			data, err := c.st.Data(ctx, it.ID)
			if err != nil {
				return err
			}
			got := data.Items
			if plain && it.Kind != store.KindImage && it.Kind != store.KindFile {
				text := it.Text
				if b, ok := firstText(got); ok {
					text = b
				}
				got = []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte(text)}}}}
			}
			items = append(items, got...)
		}
	}
	if len(items) == 0 {
		items = []macos.Item{{}}
	}
	marked := make([]macos.Item, len(items))
	copy(marked, items)
	marked[0].Reps = append(append([]macos.Rep(nil), items[0].Reps...),
		macos.Rep{Type: mark, Data: []byte(strconv.FormatInt(its[0].ID, 10))})
	count, err := macos.Write(marked)
	c.watcher.Seen(count)
	return err
}

func firstText(items []macos.Item) (string, bool) {
	for _, it := range items {
		if b, ok := it.Get(capture.TypeText); ok {
			return string(b), true
		}
	}
	return "", false
}

// paste writes items to the pasteboard and, unless the user pastes to the
// clipboard only, presses ⌘V in the app they are in once hide has given
// the keyboard back to it.
func (c *core) paste(ctx context.Context, its []store.Item, plain bool, hide func()) error {
	s := c.set.Get()
	if s.AlwaysPlain {
		plain = true
	}
	if err := c.writeAll(ctx, its, plain); err != nil {
		return err
	}
	if hide != nil {
		hide()
	}
	if s.PasteTarget == settings.ToActiveApp && macos.IsTrusted() {
		go func() {
			time.Sleep(90 * time.Millisecond)
			macos.PressPaste()
		}()
		if s.SoundEffects && c.sound != nil {
			c.sound("Paste")
		}
	}
	return nil
}

func (c *core) ocrWorker() {
	ctx := context.Background()
	for id := range c.ocr {
		it, ok, err := c.st.Item(ctx, id)
		if err != nil || !ok || it.Meta.OCRDone {
			continue
		}
		img := it.Preview
		if data, err := c.st.Data(ctx, id); err == nil && len(data.Items) > 0 {
			for _, t := range []string{capture.TypePNG, capture.TypeTIFF, capture.TypeJPEG, capture.TypeHEIC} {
				if b, ok := data.Items[0].Get(t); ok {
					img = b
					break
				}
			}
		}
		if len(img) == 0 {
			continue
		}
		text, err := macos.RecognizeText(img)
		if err != nil && err != macos.ErrNoText {
			log.Print("ocr: ", err)
		}
		it.Meta.OCR, it.Meta.OCRDone = text, true
		if err := c.st.SetMeta(ctx, id, it.Meta, nil); err == nil {
			c.changed()
		}
	}
}

// recognize runs OCR on an item now, for the preview's button, and
// returns its text.
func (c *core) recognize(id int64) {
	c.queue(c.ocr, id)
}

func (c *core) linkWorker() {
	for id := range c.link {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		it, ok, err := c.st.Item(ctx, id)
		if err != nil || !ok || it.Meta.LinkFetched {
			cancel()
			continue
		}
		info, err := capture.FetchLink(ctx, it.Meta.URL)
		it.Meta.LinkFetched = true
		if err == nil {
			it.Meta.LinkTitle, it.Meta.LinkDesc = info.Title, info.Description
		}
		var preview []byte
		if len(info.Image) > 0 {
			preview = info.Image
		}
		if err := c.st.SetMeta(ctx, id, it.Meta, preview); err == nil {
			c.changed()
		}
		cancel()
	}
}

// fileIcon draws a file's icon as PNG, px pixels square.
func fileIcon(path string, px int) ([]byte, error) {
	return mygo.Shell.FileIcon(path, px)
}

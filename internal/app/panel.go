package app

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// Geometry of the panel, in points.
const (
	panelHeight = 332
	toolbarH    = 64
	cardW       = 240
	cardH       = 240
	cardGap     = 24
	stripPadX   = 24
	headerH     = 52
	footerH     = 30
	ringW       = 4
	cardRadius  = 12
)

// panel is the strip at the bottom of the screen that shows the history
// and the pinboards. Its state is read and changed on the main thread.
type panel struct {
	a   *arilo
	win *mygo.Window

	list      int64 // store.History or a pinboard's ID
	pinboards []store.Pinboard
	items     []store.Item
	sel       int
	scroll    ui.ScrollState
	loaded    bool
	gen       int // reload generation, so a stale load is dropped

	searching bool
	query     string
	searchH   ui.Handle
	rootH     ui.Handle

	renaming         int64 // item being renamed in its header
	renameText       string
	renameWasFocused bool
	renameBoard      int64 // pinboard tab being renamed
	boardText        string
	boardWasFocused  bool
	confirmDel       int64 // pinboard asked about deleting

	tipIDs []string // tips that apply, decided as the panel shows

	// Handles of the tabs and cards, by list and item, and where they
	// were in the last frame.
	tabH     map[int64]*ui.Handle
	cardH    map[int64]*ui.Handle
	tabRect  map[int64]ui.Rect
	cardRect map[int64]ui.Rect

	pendingPreview int64   // an item whose preview opens once its card is laid out
	width          float32 // of the panel, as its last frame had it

	// noNativeDrag keeps drags of cards within the window: tests, whose
	// Tester runs no system drag session, set it.
	noNativeDrag bool

	target    macos.App // the app pasting goes to
	hasTarget bool

	thumbs map[int64]*thumb
	icons  map[string]*ui.Bitmap

	openerCache map[string][]macos.Opener // by file extension or URL scheme

	picked map[int64]bool // other cards chosen with p.sel (select.go)
	anchor int            // where ⇧ chooses from
}

// thumb is a card's decoded preview, loaded off the main thread.
type thumb struct {
	bm      *ui.Bitmap
	loading bool
	stamp   string // what it was loaded for; a change reloads it
}

func newPanel(a *arilo) *panel {
	p := &panel{a: a, thumbs: map[int64]*thumb{}, icons: map[string]*ui.Bitmap{}}
	p.initHandles()
	p.openerCache = map[string][]macos.Opener{}
	p.picked = map[int64]bool{}
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Arilo",
		Panel:             true,
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		Vibrancy:          mygo.VibrancyHUD,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Width:             1280,
		Height:            panelHeight,
		Content:           ui.View(p.view),
	})
	p.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			p.hide()
		}
	})
	macos.ForwardCommandKeys(p.win.NativeHandle())
	p.win.OnBlur(func() {
		if !a.keepPanel {
			p.hide()
		}
	})
	return p
}

// show slides the panel up along the bottom of the display the pointer is
// on, over the Dock, with the newest item chosen.
func (p *panel) show() {
	p.target, p.hasTarget = macos.FrontmostApp()
	if p.hasTarget && p.target.PID == p.a.core.selfPID {
		p.hasTarget = false
	}
	p.win.SetContentProtection(!p.a.core.set.Get().ShowDuringScreenSharing)
	p.pickOne(0)
	p.scroll.X = 0
	p.searching, p.query = false, ""
	p.refreshTips()
	p.reload()
	p.win.Show()
	macos.PlaceAlongBottom(p.win.NativeHandle(), panelHeight)
	p.rootH.Focus()
}

func (p *panel) initHandles() {
	p.tabH, p.cardH = map[int64]*ui.Handle{}, map[int64]*ui.Handle{}
	p.tabRect, p.cardRect = map[int64]ui.Rect{}, map[int64]ui.Rect{}
}

// update runs fn on the main thread and draws the panel again; without a
// window, as in tests, it runs fn at once.
func (p *panel) update(fn func()) {
	if p.win == nil {
		fn()
		return
	}
	p.win.Update(fn)
}

func (p *panel) hide() {
	p.renaming, p.renameBoard, p.pendingPreview = 0, 0, 0
	if pv := p.a.win.preview; pv != nil {
		pv.close()
	}
	if p.win != nil {
		p.win.Hide()
	}
}

func (p *panel) toggle() {
	if p.win.IsVisible() {
		p.hide()
	} else {
		p.show()
	}
}

// reload queries the list the panel shows, off the main thread.
func (p *panel) reload() {
	p.gen++
	gen, list, query := p.gen, p.list, p.query
	st := p.a.core.st
	go func() {
		ctx := context.Background()
		boards, err := st.Pinboards(ctx)
		if err != nil {
			log.Print("pinboards: ", err)
		}
		q := parseQuery(query)
		q.ListID, q.Light = list, true
		items, err := st.Items(ctx, q)
		if err != nil {
			log.Print("items: ", err)
		}
		p.update(func() {
			if gen != p.gen {
				return
			}
			focus, hasFocus := p.current()
			var anchorID int64
			if p.anchor >= 0 && p.anchor < len(p.items) {
				anchorID = p.items[p.anchor].ID
			}
			p.pinboards, p.items, p.loaded = boards, items, true
			if p.list != store.History && p.board(p.list) == nil {
				p.list = store.History
				p.reload()
				return
			}
			p.sel = max(0, min(p.sel, len(p.items)-1))
			if len(p.picked) > 0 {
				p.anchor = p.sel
				for i, it := range p.items {
					if hasFocus && it.ID == focus.ID {
						p.sel = i
					}
					if it.ID == anchorID {
						p.anchor = i
					}
				}
			}
			p.pruneThumbs()
			p.forgetHandles()
			p.prunePicked()
		})
	}()
}

// parseQuery reads kind words out of a search: "图片" or
// "image" finds images.
func parseQuery(s string) store.Query {
	kinds := map[string]store.Kind{
		"文本": store.KindText, "text": store.KindText,
		"链接": store.KindLink, "link": store.KindLink, "links": store.KindLink,
		"图片": store.KindImage, "image": store.KindImage, "images": store.KindImage,
		"文件": store.KindFile, "file": store.KindFile, "files": store.KindFile,
		"颜色": store.KindColor, "color": store.KindColor, "colors": store.KindColor,
	}
	var q store.Query
	var rest []string
	for _, w := range strings.Fields(s) {
		if k, ok := kinds[strings.ToLower(w)]; ok {
			q.Kinds = append(q.Kinds, k)
		} else {
			rest = append(rest, w)
		}
	}
	q.Text = strings.Join(rest, " ")
	return q
}

func (p *panel) board(id int64) *store.Pinboard {
	for i := range p.pinboards {
		if p.pinboards[i].ID == id {
			return &p.pinboards[i]
		}
	}
	return nil
}

func (p *panel) current() (store.Item, bool) {
	if p.sel < 0 || p.sel >= len(p.items) {
		return store.Item{}, false
	}
	return p.items[p.sel], true
}

// selectList shows the history or a pinboard.
func (p *panel) selectList(id int64) {
	if p.list == id {
		return
	}
	p.list, p.scroll.X = id, 0
	p.pickOne(0)
	p.items, p.loaded = nil, false
	p.reload()
}

// cycleList shows the next (+1) or previous (-1) list.
func (p *panel) cycleList(dir int) {
	ids := []int64{store.History}
	for _, b := range p.pinboards {
		ids = append(ids, b.ID)
	}
	at := 0
	for i, id := range ids {
		if id == p.list {
			at = i
		}
	}
	p.selectList(ids[(at+dir+len(ids))%len(ids)])
}

func (p *panel) view(c *ui.Context) {
	t := c.Theme()
	root := c.Root()
	if c.Vibrancy() {
		root.Background(ui.Transparent)
	} else {
		root.Background(pal(t).panel)
	}
	p.width, _ = c.Size()
	p.keys(c)
	p.openPendingPreview(c)

	ui.Column(c).Fill().Bind(&p.rootH).Focusable().FocusRing(false).
		HandleInput(p.typeToSearch).
		Children(func() {
			p.toolbar(c)
			p.strip(c)
		})
	p.dialogs(c)
	p.trackRects(c)
}

// openPendingPreview opens the preview asked for once its card shows,
// laid out and still, so the bubble points at it.
func (p *panel) openPendingPreview(c *ui.Context) {
	if p.pendingPreview == 0 {
		return
	}
	it, ok := p.current()
	if !ok || it.ID != p.pendingPreview {
		p.pendingPreview = 0
		return
	}
	r := handleOf(p.cardH, it.ID).Bounds(c)
	if r.W == 0 || p.scroll.Scrolling() {
		c.Invalidate()
		return
	}
	p.pendingPreview = 0
	if p.a.win.preview != nil {
		p.a.win.preview.show(it, r)
	}
}

// typeToSearch starts a search with the first letter typed over the
// panel.
func (p *panel) typeToSearch(ev ui.InputEvent) bool {
	if p.searching || ev.Kind != ui.InputText || ev.Mods&(ui.Super|ui.Ctrl) != 0 {
		return false
	}
	if strings.TrimSpace(ev.Text) == "" {
		return false
	}
	p.searching = true
	p.query += ev.Text
	p.searchH.Focus()
	p.pickOne(0)
	p.reload()
	return true
}

// keys handles the panel's keyboard, while no text field takes the keys.
func (p *panel) keys(c *ui.Context) {
	editing := p.renaming != 0 || p.renameBoard != 0
	if c.Shortcut(0, ui.KeyEscape) && !editing {
		switch {
		case len(p.picked) > 0:
			p.pickNone()
		case p.query != "":
			p.query = ""
			p.pickOne(0)
			p.reload()
		case p.searching:
			p.searching = false
			p.rootH.Focus()
		default:
			p.hide()
		}
	}
	if editing {
		return
	}
	n := len(p.items)
	if c.Shortcut(0, ui.KeyRight) && p.sel < n-1 {
		p.pickOne(p.sel + 1)
		p.reveal()
	}
	if c.Shortcut(0, ui.KeyLeft) && p.sel > 0 {
		p.pickOne(p.sel - 1)
		p.reveal()
	}
	if c.Shortcut(ui.Shift, ui.KeyRight) && p.sel < n-1 {
		p.pickRange(p.sel + 1)
		p.reveal()
	}
	if c.Shortcut(ui.Shift, ui.KeyLeft) && p.sel > 0 {
		p.pickRange(p.sel - 1)
		p.reveal()
	}
	if c.Shortcut(ui.Super, ui.KeyA) {
		p.pickAll()
	}
	if c.Shortcut(0, ui.KeyHome) || c.Shortcut(ui.Super, ui.KeyUp) {
		p.pickOne(0)
		p.reveal()
	}
	if c.Shortcut(0, ui.KeyEnd) || c.Shortcut(ui.Super, ui.KeyDown) {
		p.pickOne(max(0, n-1))
		p.reveal()
	}
	if c.Shortcut(0, ui.KeyEnter) {
		p.pasteSelected(false)
	}
	if pm := modName(p.a.core.set.Get().Shortcuts.PlainTextMod); pm != 0 && c.Shortcut(pm, ui.KeyEnter) {
		p.pasteSelected(true)
	}
	if c.Shortcut(ui.Super, ui.KeyC) {
		p.copySelected(false)
	}
	if c.Shortcut(ui.Super, ui.KeyBackspace) || (!p.searching && c.Shortcut(0, ui.KeyBackspace)) {
		p.deleteSelection()
	}
	if c.Shortcut(ui.Super, ui.KeyR) && !p.multi() {
		if it, ok := p.current(); ok {
			p.startRename(it)
		}
	}
	if c.Shortcut(ui.Super, ui.KeyD) && !p.multi() {
		if it, ok := p.current(); ok {
			p.duplicate(it)
		}
	}
	if c.Shortcut(ui.Super|ui.Shift|ui.Alt, ui.KeyC) {
		p.copySelected(true)
	}
	if c.Shortcut(ui.Super, ui.KeyE) && !p.multi() {
		if it, ok := p.current(); ok && editable(it) {
			p.a.openEditor(it)
		}
	}
	if c.Shortcut(ui.Super, ui.KeyN) {
		p.a.newTextItem()
	}
	if c.Shortcut(ui.Super, ui.KeyF) {
		p.searching = true
		p.searchH.Focus()
	}
	sc := p.a.core.set.Get().Shortcuts
	if shortcutPressed(c, sc.NextPinboard) {
		p.cycleList(1)
	}
	if shortcutPressed(c, sc.PrevPinboard) {
		p.cycleList(-1)
	}
	if c.Shortcut(ui.Super, ui.KeyComma) {
		p.a.openSettings()
	}
	if c.Shortcut(ui.Super, ui.KeyT) {
		p.a.togglePause()
	}
	if !p.searching && c.Shortcut(0, ui.KeySpace) {
		if it, ok := p.current(); ok {
			p.a.openPreview(it)
		}
	}
	// Quick Paste: the modifier with 1…9 pastes the nth card in view;
	// with the plain text modifier too, as plain text.
	qm, pm := modName(sc.QuickPasteMod), modName(sc.PlainTextMod)
	for i := 0; i < 9; i++ {
		for _, plain := range []bool{false, true} {
			mods := qm
			if plain {
				mods |= pm
			}
			if qm != 0 && c.Shortcut(mods, ui.Key1+ui.Key(i)) {
				if at := p.firstVisible() + i; at < n {
					p.pickOne(at)
					p.pasteSelected(plain)
				}
			}
		}
	}
}

// pitch is the distance between the starts of two cards.
const pitch = cardW + cardGap

// leading is the width before the first item card: the tips.
func (p *panel) leading() float32 {
	n := len(p.tips())
	if n == 0 {
		return 0
	}
	return float32(n) * (tipW + cardGap)
}

func (p *panel) firstVisible() int {
	x := p.scroll.X - p.leading()
	if x <= 0 {
		return 0
	}
	return int((x + pitch - 1) / pitch)
}

// reveal scrolls the chosen card into view. Cards out of view are not
// built, so this moves the offset before the build.
func (p *panel) reveal() {
	w := p.width
	x0 := stripPadX + p.leading() + float32(p.sel)*pitch
	if x0-stripPadX < p.scroll.X {
		p.scroll.ScrollTo(max(0, x0-stripPadX), 0, ui.Snappy)
	} else if x0+cardW+stripPadX > p.scroll.X+w {
		p.scroll.ScrollTo(x0+cardW+stripPadX-w, 0, ui.Snappy)
	}
}

// pasteSelected pastes the chosen item into the app the user was in.
func (p *panel) pasteSelected(plain bool) {
	its := p.selection()
	if len(its) == 0 {
		return
	}
	p.hide()
	target, has := p.target, p.hasTarget
	go func() {
		if has {
			macos.Activate(target.PID)
		}
		if err := p.a.core.paste(context.Background(), its, plain, nil); err != nil {
			log.Print("paste: ", err)
			return
		}
		s := p.a.core.set.Get()
		if s.PasteTarget == settings.ToActiveApp && !s.NoPastePrompt && !macos.IsTrusted() {
			name := l10n.T("general.current-app")
			if has && target.Name != "" {
				name = target.Name
			}
			p.a.askToPasteDirectly(name)
		}
	}()
}

// copySelected puts the chosen item on the clipboard and keeps the panel.
func (p *panel) copySelected(plain bool) {
	its := p.selection()
	if len(its) == 0 {
		return
	}
	go func() {
		if err := p.a.core.writeAll(context.Background(), its, plain); err != nil {
			log.Print("copy: ", err)
			return
		}
		mygo.RunOnMain(p.a.flashCopied)
	}()
	p.hide()
}

func (p *panel) delete(it store.Item) {
	go func() {
		if err := p.a.core.st.Delete(context.Background(), it.ID); err != nil {
			log.Print("delete: ", err)
		}
		p.update(p.reload)
	}()
}

// duplicate copies an item next to it, as a new copy made now.
func (p *panel) duplicate(it store.Item) {
	go func() {
		id, err := p.a.core.st.Duplicate(context.Background(), it.ID)
		if err != nil {
			log.Print("duplicate: ", err)
			return
		}
		p.update(func() {
			p.reload()
			// The copy is the newest of the history, or next in its pinboard.
			if p.list == store.History {
				p.pickOne(0)
			}
			_ = id
		})
	}()
}

func (p *panel) startRename(it store.Item) {
	p.renaming = it.ID
	p.renameText = it.Title
	if p.renameText == "" {
		p.renameText = kindTitle(it)
	}
}

func (p *panel) commitRename() {
	id, title := p.renaming, strings.TrimSpace(p.renameText)
	p.renaming = 0
	p.rootH.Focus()
	if id == 0 {
		return
	}
	for _, it := range p.items {
		if it.ID == id && title == kindTitle(it) && it.Title == "" {
			return // unchanged
		}
	}
	go func() {
		if err := p.a.core.st.SetTitle(context.Background(), id, title); err != nil {
			log.Print("rename: ", err)
		}
		p.update(p.reload)
	}()
}

// pin moves an item to a pinboard, or out of one with store.History.
func (p *panel) pin(it store.Item, board int64) {
	go func() {
		if err := p.a.core.st.Pin(context.Background(), it.ID, board); err != nil {
			log.Print("pin: ", err)
		}
		p.update(p.reload)
	}()
}

// newPinboard creates an untitled pinboard in the next color, pins it
// when given an item, and starts renaming its tab.
func (p *panel) newPinboard(pin *store.Item) {
	color := len(p.pinboards) % len(store.PinboardColors)
	if len(p.pinboards) == 0 {
		color = 5 // a fresh history starts on purple
	}
	go func() {
		ctx := context.Background()
		b, err := p.a.core.st.CreatePinboard(ctx, l10n.T("general.untitled"), color)
		if err != nil {
			log.Print("pinboard: ", err)
			return
		}
		if pin != nil {
			if err := p.a.core.st.Pin(ctx, pin.ID, b.ID); err != nil {
				log.Print("pin: ", err)
			}
		}
		p.update(func() {
			if pin == nil {
				p.renameBoard, p.boardText = b.ID, b.Name
			}
			p.reload()
		})
	}()
}

func (p *panel) updatePinboard(b store.Pinboard) {
	go func() {
		if err := p.a.core.st.UpdatePinboard(context.Background(), b); err != nil {
			log.Print("pinboard: ", err)
		}
		p.update(p.reload)
	}()
}

func (p *panel) deletePinboard(id int64) {
	if p.list == id {
		p.selectList(store.History)
	}
	go func() {
		if err := p.a.core.st.DeletePinboard(context.Background(), id); err != nil {
			log.Print("pinboard: ", err)
		}
		p.update(p.reload)
	}()
}

func (p *panel) dialogs(c *ui.Context) {
	if p.confirmDel != 0 {
		open := true
		name := ""
		if b := p.board(p.confirmDel); b != nil {
			name = b.Name
		}
		switch ui.AlertDialog(c, &open, l10n.F("alert.delete-pinboard.title", name), l10n.T("alert.delete-pinboard.text"),
			l10n.T("general.action.cancel"), l10n.T("general.action.delete")) {
		case 1:
			p.deletePinboard(p.confirmDel)
			p.confirmDel = 0
		case 0, ui.AlertDismissed:
			p.confirmDel = 0
		}
		if !open {
			p.confirmDel = 0
		}
	}
}

// pasteTargetName names the app pasting goes to, for the context menu.
func (p *panel) pasteTargetName() string {
	if p.hasTarget && p.target.Name != "" {
		return p.target.Name
	}
	return l10n.T("general.current-app")
}

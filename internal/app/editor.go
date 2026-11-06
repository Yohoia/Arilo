package app

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"arilo/internal/capture"
	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/store"
)

// editor is a window editing an item, as Paste's: a text with its formats,
// or an image turned a quarter at a time; or a new text item. It is read
// and changed on the main thread.
type editor struct {
	a    *arilo
	win  *mygo.Window
	it   store.Item // ID 0 for a new item
	list int64      // the list a new item goes to

	doc     *richtext.Document
	orig    richtext.Text
	img     image.Image // the image at full size, as copied
	bm      *ui.Bitmap
	turns   int // quarter turns clockwise
	loading bool
	saving  bool
}

func (a *arilo) openEditor(it store.Item) {
	if it.Kind != store.KindText && it.Kind != store.KindImage {
		return
	}
	a.panel.hide()
	if ed, ok := a.win.editors[it.ID]; ok {
		showWindow(ed.win)
		return
	}
	ed := &editor{a: a, it: it, loading: true}
	w, h := 390, 316
	if it.Kind == store.KindImage {
		w, h = imageFrame(it.Meta.Width, it.Meta.Height, 522, 588)
		w = max(w, 360)
	}
	ed.open(w, h)
	go ed.load()
}

func (a *arilo) newTextItem() {
	list := a.panel.list
	a.panel.hide()
	ed := &editor{a: a, list: list, it: store.Item{Kind: store.KindText}}
	ed.doc = richtext.NewDocument(richtext.NewText(""))
	ed.open(500, 360)
}

func (ed *editor) open(w, h int) {
	title := l10n.T("general.new-text-item")
	if ed.it.ID != 0 {
		title = l10n.T("general.action.edit") + " " + itemTitle(ed.it)
	}
	ed.win = mygo.NewWindow(mygo.WindowOptions{
		Title: title, Width: w, Height: h, MinWidth: 320, MinHeight: 220,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, DisableFullScreen: true,
		Content: ui.View(ed.view),
	})
	if ed.a.win.editors == nil {
		ed.a.win.editors = map[int64]*editor{}
	}
	key := ed.it.ID
	if key == 0 {
		key = -time.Now().UnixNano() // each new item has a window of its own
	}
	ed.a.win.editors[key] = ed
	ed.win.OnClosed(func() { delete(ed.a.win.editors, key) })
	ed.win.Center()
	showWindow(ed.win)
}

// load reads the item's text with its formats, or its image.
func (ed *editor) load() {
	data, err := ed.a.core.st.Data(context.Background(), ed.it.ID)
	if err != nil {
		log.Print("edit: ", err)
	}
	var doc *richtext.Document
	var img image.Image
	var bm *ui.Bitmap
	switch ed.it.Kind {
	case store.KindText:
		doc = richtext.NewDocument(itemRichText(data, ed.it))
	case store.KindImage:
		if len(data.Items) > 0 {
			for _, t := range []string{capture.TypePNG, capture.TypeTIFF, capture.TypeJPEG, capture.TypeHEIC} {
				if b, ok := data.Items[0].Get(t); ok {
					if p, _, _, ok := capture.ToPNG(b); ok {
						img, _ = png.Decode(bytes.NewReader(p))
					}
					break
				}
			}
		}
		if img != nil {
			bm = ui.NewBitmap(img)
		}
	}
	ed.win.Update(func() {
		ed.loading, ed.img, ed.bm = false, img, bm
		if doc != nil {
			ed.doc, ed.orig = doc, doc.Text()
		}
	})
}

func (ed *editor) changed() bool {
	if ed.it.Kind == store.KindImage {
		return ed.turns%4 != 0
	}
	if ed.doc == nil {
		return false
	}
	if ed.it.ID == 0 {
		return strings.TrimSpace(ed.doc.Text().PlainText()) != ""
	}
	return !ed.doc.Text().Same(ed.orig)
}

func (ed *editor) view(c *ui.Context) {
	t := c.Theme()
	c.Root().Background(t.Background)
	if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(ui.Super, ui.KeyW) {
		ed.win.Close()
		return
	}
	if (c.Shortcut(ui.Super, ui.KeyS) || c.Shortcut(ui.Super, ui.KeyEnter)) && ed.changed() {
		ed.save()
	}
	ui.Column(c).Fill().Children(func() {
		ed.toolbar(c)
		ui.Divider(c)
		ui.Column(c).Grow(1).Clip().Children(func() {
			switch {
			case ed.loading:
			case ed.it.Kind == store.KindImage:
				ed.imageCanvas(c)
			case ed.doc != nil:
				ui.Box(c).Fill().Padding(12, 14).Children(func() {
					richtext.EditorBase(c.Key("doc"), ed.doc, richtext.EditorOptions{
						Label: l10n.T("general.text"), Placeholder: l10n.T("general.text"), NoMarkdown: true,
					}).Fill().AutoFocus()
				})
			}
		})
		ui.Divider(c)
		ui.Row(c).Height(28).Shrink(0).Center().Children(func() {
			ui.Text(c, ed.footer()).FontSize(12).TextColor(t.TextMuted)
		})
	})
}

func (ed *editor) footer() string {
	if ed.it.Kind == store.KindImage {
		w, h := ed.it.Meta.Width, ed.it.Meta.Height
		if ed.turns%2 == 1 {
			w, h = h, w
		}
		return strconv.Itoa(w) + " × " + strconv.Itoa(h)
	}
	m := store.Meta{}
	if ed.doc != nil {
		m = capture.TextMeta(ed.doc.Text().PlainText())
	}
	return l10n.Chars(m.Chars) + " · " + l10n.Words(m.Words) + " · " + l10n.Lines(m.Lines)
}

func (ed *editor) toolbar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(44).Shrink(0).PaddingX(10).Gap(4).AlignItems(ui.Center).DragWindow().Children(func() {
		if textButton(c, l10n.T("general.action.cancel"), t.Text, l10n.T("edit-item.toolbar.discard-changes")).Clicked() {
			ed.win.Close()
		}
		ui.Spacer(c)
		if ed.it.Kind == store.KindImage {
			if iconButton(c, icRotateL, l10n.T("edit-item.toolbar.image.rotate-left"), 15).Clicked() {
				ed.turns = (ed.turns + 3) % 4
			}
			if iconButton(c, icRotateR, l10n.T("edit-item.toolbar.image.rotate-right"), 15).Clicked() {
				ed.turns = (ed.turns + 1) % 4
			}
		} else if ed.doc != nil {
			f := ed.doc.Formatting()
			for _, b := range []struct {
				label, tip string
				on         richtext.FormatState
				do         func()
				style      func(ui.Element) ui.Element
			}{
				{"B", "edit-item.toolbar.text.bold", f.Bold, ed.doc.ToggleBold, func(e ui.Element) ui.Element { return e.Bold() }},
				{"I", "edit-item.toolbar.text.italic", f.Italic, ed.doc.ToggleItalic, func(e ui.Element) ui.Element { return e.Italic() }},
				{"U", "edit-item.toolbar.text.underline", f.Underline, ed.doc.ToggleUnderline, func(e ui.Element) ui.Element { return e.Underline() }},
				{"S", "edit-item.toolbar.text.strikethrough", f.Strikethrough, ed.doc.ToggleStrikethrough, func(e ui.Element) ui.Element { return e.Strikethrough() }},
			} {
				fb := ui.ButtonBase(c.Key(b.label)).Size(28, 26).Radius(6).Label(l10n.T(b.tip)).Tooltip(l10n.T(b.tip))
				if b.on == richtext.FormatOn {
					fb.Background(t.Text.Alpha(0.12))
				} else if fb.Hovered() {
					fb.Background(t.Text.Alpha(0.06))
				}
				fb.Children(func() {
					ui.Row(c).Fill().Center().Children(func() {
						b.style(ui.Text(c, b.label).FontSize(15).TextColor(t.Text))
					})
				})
				if fb.Clicked() {
					b.do()
				}
			}
		}
		ui.Spacer(c)
		label, tip := l10n.T("general.action.save"), l10n.T("edit-item.toolbar.save-changes")
		if ed.it.ID == 0 {
			label, tip = l10n.T("create-item.action.create"), l10n.T("create-item.action-tooltip.create-text-item")
		}
		col := t.Accent
		ok := ed.changed() && !ed.saving
		if !ok {
			col = t.TextMuted.Alpha(0.6)
		}
		if textButton(c, label, col, tip).Disabled(!ok).Clicked() {
			ed.save()
		}
	})
}

func (ed *editor) imageCanvas(c *ui.Context) {
	bm, turns := ed.bm, ed.turns
	dark := c.Theme().Dark
	ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
		drawChecker(pt, r, dark)
		if bm == nil {
			return
		}
		iw, ih := bm.Size()
		w, h := float32(iw)/2, float32(ih)/2
		if turns%2 == 1 {
			w, h = h, w
		}
		s := min(1, (r.W-24)/w, (r.H-24)/h)
		w, h = w*s, h*s
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		// Draw it upright, then turn it about the middle.
		dw, dh := w, h
		if turns%2 == 1 {
			dw, dh = h, w
		}
		pt.Transform(ui.Rotation(float32(turns)*90), cx, cy, func() {
			pt.Image(bm, ui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}, ui.FillBox)
		})
	})
}

func (ed *editor) save() {
	if ed.saving {
		return
	}
	ed.saving = true
	it := ed.it
	var text richtext.Text
	if ed.doc != nil {
		text = ed.doc.Text()
	}
	img, turns, list := ed.img, ed.turns, ed.list
	core := ed.a.core
	go func() {
		ctx := context.Background()
		var err error
		switch {
		case it.Kind == store.KindImage:
			err = saveImage(ctx, core, it, img, turns)
		case it.ID == 0:
			err = createText(ctx, core, list, text)
		default:
			err = saveText(ctx, core, it, text)
		}
		ed.win.Update(func() {
			ed.saving = false
			if err != nil {
				log.Print("save: ", err)
				go mygo.Dialog.Error(l10n.T("general.error"), err.Error())
				return
			}
			core.changed()
			ed.win.Close()
		})
	}()
}

// textData is the pasteboard content of a text: plain, and as HTML when
// it has formats.
func textData(t richtext.Text) (store.Item, store.Data) {
	plain := t.PlainText()
	reps := []macos.Rep{{Type: capture.TypeText, Data: []byte(plain)}}
	rich := false
	for _, r := range t.Runs(0, t.Len()) {
		a := r.Attributes
		if a.Weight >= 600 || a.Italic || a.Underline || a.Strikethrough || a.Link != "" || a.Code {
			rich = true
			break
		}
	}
	if rich {
		reps = append(reps, macos.Rep{Type: capture.TypeHTML, Data: []byte(t.HTML())})
	}
	data := store.Data{Items: []macos.Item{{Reps: reps}}}
	it, _, _ := capture.Classifier{}.Classify(data.Items)
	it.Meta.Rich = rich
	return it, data
}

func saveText(ctx context.Context, c *core, it store.Item, t richtext.Text) error {
	next, data := textData(t)
	it.Kind, it.Text, it.Meta, it.Checksum, it.Preview = next.Kind, next.Text, next.Meta, next.Checksum, next.Preview
	if it.Kind == store.KindLink && c.set.Get().LinkPreviews {
		defer c.queue(c.link, it.ID)
	}
	return c.st.Replace(ctx, it, data)
}

func createText(ctx context.Context, c *core, list int64, t richtext.Text) error {
	it, data := textData(t)
	if strings.TrimSpace(it.Text) == "" {
		return nil
	}
	now := time.Now()
	if old, ok, err := c.st.FindByChecksum(ctx, it.Checksum); err == nil && ok {
		return c.st.Touch(ctx, old.ID, selfBundleID, now)
	}
	it.ListID, it.AppID, it.Created, it.Copied = list, selfBundleID, now, now
	id, err := c.st.Insert(ctx, it, data)
	if err == nil {
		c.enrich(id, it, c.set.Get())
	}
	return err
}

// saveImage turns an image by quarter turns and saves it as PNG, whose
// text is recognized again.
func saveImage(ctx context.Context, c *core, it store.Item, img image.Image, turns int) error {
	if img == nil || turns%4 == 0 {
		return nil
	}
	out := rotate(img, turns)
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		return err
	}
	data := store.Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: capture.TypePNG, Data: b.Bytes()}}}}}
	next, _, _ := capture.Classifier{}.Classify(data.Items)
	it.Meta.Width, it.Meta.Height = out.Bounds().Dx(), out.Bounds().Dy()
	it.Meta.OCR, it.Meta.OCRDone = "", false
	it.Preview, it.Checksum = next.Preview, next.Checksum
	if err := c.st.Replace(ctx, it, data); err != nil {
		return err
	}
	c.queue(c.ocr, it.ID)
	return nil
}

// rotate turns an image by quarter turns clockwise.
func rotate(src image.Image, turns int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	in := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(in, in.Bounds(), src, b.Min, draw.Src)
	switch turns % 4 {
	case 1, 3:
		out := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				si := in.PixOffset(x, y)
				var dx, dy int
				if turns%4 == 1 {
					dx, dy = h-1-y, x
				} else {
					dx, dy = y, w-1-x
				}
				copy(out.Pix[out.PixOffset(dx, dy):][:4], in.Pix[si:si+4])
			}
		}
		return out
	case 2:
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				copy(out.Pix[out.PixOffset(w-1-x, h-1-y):][:4], in.Pix[in.PixOffset(x, y):][:4])
			}
		}
		return out
	}
	return in
}

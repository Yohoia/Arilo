package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"arilo/internal/capture"
	"arilo/internal/l10n"
	"arilo/internal/store"
)

// preview is the bubble that shows an item whole, above its card, as
// Paste's does when Space is pressed: text to read and select, an image
// to zoom, a file's name and size, a color's values. It is read and
// changed on the main thread.
type preview struct {
	a   *arilo
	win *mygo.Window
	it  store.Item

	doc     *richtext.Document // the text, read-only
	img     *ui.Bitmap         // the image at full size
	showOCR bool
	zoom    float32 // 0 fits the image; otherwise its scale
	pan     struct{ X, Y float32 }
	gen     int
}

// openPreview shows an item's preview above its card, or closes the one
// that shows it. The bubble opens in a frame of the panel's where the card
// is in view and laid out, to point at it.
func (a *arilo) openPreview(it store.Item) {
	pv := a.win.preview
	if pv != nil && pv.win != nil && pv.it.ID == it.ID {
		pv.close()
		return
	}
	if pv == nil {
		pv = &preview{a: a}
		a.win.preview = pv
	}
	pv.close()
	a.panel.pendingPreview = it.ID
	a.panel.win.Invalidate()
}

// previewSize is how large a preview of an item is, as Paste's: text
// 416×342, an image to its proportions, files wide.
func previewSize(it store.Item) (int, int) {
	switch it.Kind {
	case store.KindImage:
		return imageFrame(it.Meta.Width, it.Meta.Height, 548, 614)
	case store.KindFile:
		if len(it.Meta.Paths) == 1 && it.Meta.Width > 0 {
			return imageFrame(it.Meta.Width, it.Meta.Height, 548, 614)
		}
		return 520, 380
	case store.KindColor:
		return 320, 300
	case store.KindLink:
		return 440, 360
	}
	return 416, 342
}

// imageFrame fits an image of w×h pixels, at 2×, with the preview's bars,
// in maxW×maxH points, no smaller than 320×240.
func imageFrame(w, h, maxW, maxH int) (int, int) {
	const bars = previewBar + previewFoot
	if w <= 0 || h <= 0 {
		return maxW, maxH
	}
	pw, ph := float64(w)/2, float64(h)/2
	s := math.Min(1, math.Min(float64(maxW-16)/pw, float64(maxH-bars-16)/ph))
	return max(320, int(pw*s)+16), max(240, int(ph*s)+bars+16)
}

const (
	previewBar  = 44
	previewFoot = 34
)

// show opens the bubble against anchor, the card's box in the panel.
func (pv *preview) show(it store.Item, anchor ui.Rect) {
	pv.close()
	p := pv.a.panel
	pv.it, pv.doc, pv.img, pv.showOCR, pv.zoom = it, nil, nil, false, 0
	pv.pan.X, pv.pan.Y = 0, 0
	pv.gen++
	w, h := previewSize(it)
	pv.a.keepPanel = true
	pv.win = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:    p.win,
		Anchor:    mygo.Rectangle{X: int(anchor.X), Y: int(anchor.Y), Width: int(anchor.W), Height: int(anchor.H)},
		Placement: mygo.PlacementTop,
		Width:     w, Height: h,
		Popover:   true,
		Focusable: true,
		Content:   ui.View(pv.view),
	})
	win := pv.win
	win.OnClosed(func() {
		if pv.win == win {
			pv.win = nil
			pv.a.keepPanel = false
			// The click that closed it went elsewhere than the panel.
			if !p.win.IsFocused() {
				p.hide()
			}
		}
	})
	win.Show()
	pv.load(it)
}

func (pv *preview) close() {
	if pv.win != nil {
		w := pv.win
		pv.win = nil
		pv.a.keepPanel = false
		w.Close()
	}
}

// load reads what the preview shows beyond the card: the whole text, the
// image at full size.
func (pv *preview) load(it store.Item) {
	gen, win := pv.gen, pv.win
	st := pv.a.core.st
	go func() {
		data, err := st.Data(context.Background(), it.ID)
		if err != nil {
			log.Print("preview: ", err)
			return
		}
		var doc *richtext.Document
		var bm *ui.Bitmap
		switch it.Kind {
		case store.KindText, store.KindLink:
			doc = richtext.NewDocument(itemRichText(data, it))
		case store.KindImage:
			bm = fullImage(data)
		case store.KindFile:
			if len(it.Meta.Paths) == 1 && it.Meta.Width > 0 {
				if b, err := readFile(it.Meta.Paths[0]); err == nil {
					bm = decodeAny(b)
				}
			}
		}
		win.Update(func() {
			if gen == pv.gen {
				pv.doc, pv.img = doc, bm
			}
		})
	}()
}

func (pv *preview) view(c *ui.Context) {
	t := c.Theme()
	if !c.Vibrancy() {
		c.Root().Background(t.Background)
	}
	it := pv.it
	p := pv.a.panel
	// The panel's keys, while the preview has the keyboard.
	switch {
	case c.Shortcut(0, ui.KeySpace), c.Shortcut(0, ui.KeyEscape):
		pv.close()
		return
	case c.Shortcut(0, ui.KeyEnter):
		pv.close()
		p.pasteSelected(false)
		return
	case c.Shortcut(0, ui.KeyRight) && p.sel < len(p.items)-1:
		pv.step(c, 1)
		return
	case c.Shortcut(0, ui.KeyLeft) && p.sel > 0:
		pv.step(c, -1)
		return
	case c.Shortcut(ui.Super, ui.KeyE) && editable(it):
		pv.close()
		pv.a.openEditor(it)
		return
	}
	ui.Column(c).Fill().Children(func() {
		pv.titleBar(c)
		ui.Column(c).Grow(1).Clip().Children(func() { pv.body(c) })
		pv.footer(c)
	})
}

// step previews the next or previous item, as the arrows choose it.
func (pv *preview) step(c *ui.Context, d int) {
	p := pv.a.panel
	p.sel += d
	p.reveal()
	pv.a.openPreview(p.items[p.sel])
}

func (pv *preview) titleBar(c *ui.Context) {
	t := c.Theme()
	it := pv.it
	ui.Row(c).Height(previewBar).Shrink(0).PaddingX(12).Gap(8).AlignItems(ui.Center).Children(func() {
		x := ui.ButtonBase(c).Size(16, 16).Radius(8).Background(t.TextMuted.Alpha(0.25)).Label(l10n.T("general.action.cancel"))
		x.Children(func() {
			ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icClose).FontSize(9).TextColor(t.Text.Alpha(0.7)) })
		})
		if x.Clicked() {
			pv.close()
		}
		if it.ListID != store.History {
			if b := pv.a.panel.board(it.ListID); b != nil {
				ui.Box(c).Size(9, 9).Radius(5).Background(ui.Hex(store.PinboardColors[b.Color%len(store.PinboardColors)]))
			}
		}
		ui.Text(c, itemTitle(it)).FontSize(14).Bold().SingleLine().Grow(1)
		if it.Kind == store.KindImage && it.Meta.OCR != "" {
			ocr := ui.ButtonBase(c).Height(24).PaddingX(8).Radius(6).Label(l10n.T("general.recognized-text"))
			if pv.showOCR {
				ocr.Background(t.Accent.Alpha(0.18))
			}
			ocr.Children(func() {
				ui.Row(c).FillHeight().Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icText).FontSize(13).TextColor(t.Text.Alpha(0.75))
					ui.Text(c, l10n.T("general.recognized-text")).FontSize(12)
				})
			})
			if ocr.Clicked() {
				pv.showOCR = !pv.showOCR
			}
		}
		if it.Kind == store.KindImage && pv.img != nil && !pv.showOCR {
			label := "1:1"
			if pv.zoom != 0 {
				label = l10n.T("general.action.done")
			}
			if iconButton(c, icZoom, label, 14).Clicked() {
				if pv.zoom == 0 {
					pv.zoom = 1
				} else {
					pv.zoom = 0
				}
				pv.pan.X, pv.pan.Y = 0, 0
			}
		}
		if editable(it) {
			e := ui.ButtonBase(c).Height(24).PaddingX(4).Label(l10n.T("general.action.edit")).Cursor(ui.CursorPointer)
			e.Children(func() {
				ui.Text(c, l10n.T("general.action.edit")).FontSize(14).FontWeight(500).TextColor(t.Accent)
			})
			if e.Clicked() {
				pv.close()
				pv.a.openEditor(it)
			}
		}
	})
}

func (pv *preview) body(c *ui.Context) {
	t := c.Theme()
	it := pv.it
	switch {
	case it.Kind == store.KindImage && pv.showOCR:
		ocr := it.Meta.OCR
		ui.Scroll(c).Fill().Children(func() {
			ui.Text(c, ocr).Padding(12, 16).FontSize(14).LineHeight(1.4).Selectable()
		})
	case it.Kind == store.KindText || it.Kind == store.KindLink && pv.doc != nil && it.Meta.LinkTitle == "":
		if pv.doc != nil {
			ui.Box(c).Fill().Padding(4, 14, 10, 14).Children(func() {
				richtext.EditorBase(c.Key(it.ID), pv.doc, richtext.EditorOptions{ReadOnly: true, Label: itemTitle(it)}).Fill()
			})
		}
	case it.Kind == store.KindLink:
		pv.linkBody(c)
	case it.Kind == store.KindImage || it.Kind == store.KindFile && it.Meta.Width > 0:
		pv.imageBody(c)
	case it.Kind == store.KindFile:
		ui.Column(c).Fill().Center().Gap(12).Children(func() {
			if len(it.Meta.Paths) > 1 {
				ui.Image(c, icDocs).Size(120, 128)
			} else if th := pv.a.panel.thumb(it); th != nil {
				ui.Image(c, th).Size(160, 160)
			} else {
				ui.Image(c, icDoc).Size(96, 120)
			}
			for i, path := range it.Meta.Paths {
				if i == 4 {
					ui.Textf(c, "… %s", l10n.Files(len(it.Meta.Paths))).FontSize(12).TextColor(t.TextMuted)
					break
				}
				ui.Text(c, filepath.Base(path)).FontSize(13).SingleLine().MaxWidth(440)
			}
		})
	case it.Kind == store.KindColor:
		pv.colorBody(c)
	default:
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Icon(c, icWarning).FontSize(40).TextColor(t.TextMuted)
			ui.Text(c, l10n.T("general.preview-unavailable.title")).FontSize(14).Bold()
			ui.Text(c, l10n.T("general.preview-unavailable.subtitle")).FontSize(12).TextColor(t.TextMuted).
				TextAlign(ui.Center).MaxWidth(320)
		})
	}
}

func (pv *preview) linkBody(c *ui.Context) {
	t := c.Theme()
	it := pv.it
	thumb := pv.a.panel.thumb(it)
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(0, 0, 12, 0).Gap(8).Children(func() {
			if thumb != nil {
				ui.Image(c, thumb).Height(200).FillWidth().Fit(ui.Cover)
			}
			ui.Column(c).PaddingX(16).Gap(6).Children(func() {
				ui.Text(c, it.Meta.LinkTitle).FontSize(16).Bold().Selectable()
				if it.Meta.LinkDesc != "" {
					ui.Text(c, it.Meta.LinkDesc).FontSize(13).TextColor(t.TextMuted).Selectable()
				}
				ui.Text(c, it.Meta.URL).FontSize(12).TextColor(t.Accent).Selectable()
			})
		})
	})
}

// imageBody draws the image on a checkerboard, fitted, or at a scale the
// user zooms with a pinch, ⌘ and the wheel, and pans by dragging.
func (pv *preview) imageBody(c *ui.Context) {
	img := pv.img
	if img == nil {
		img = pv.a.panel.thumb(pv.it)
	}
	box := ui.Box(c).Fill().Cursor(ui.CursorGrab)
	if dx, dy, ok := box.Dragged(); ok && pv.zoom != 0 {
		pv.pan.X += dx
		pv.pan.Y += dy
	}
	box.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputZoom:
			pv.setZoom(pv.currentZoom() * ev.Scale)
			return true
		case ev.Kind == ui.InputScroll && ev.Mods&ui.Super != 0:
			pv.setZoom(pv.currentZoom() * float32(math.Pow(1.0025, float64(-ev.DY))))
			return true
		case ev.Kind == ui.InputScroll && pv.zoom != 0:
			pv.pan.X -= ev.DX
			pv.pan.Y -= ev.DY
			return true
		}
		return false
	})
	dark := c.Theme().Dark
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		drawChecker(pt, r, dark)
		if img == nil {
			return
		}
		iw, ih := img.Size()
		w, h := float32(iw)/2, float32(ih)/2 // 2× pixels
		if pv.zoom == 0 {
			pt.Image(img, ui.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}, ui.ScaleDown)
			return
		}
		w, h = w*pv.zoom, h*pv.zoom
		dst := ui.Rect{X: r.X + (r.W-w)/2 + pv.pan.X, Y: r.Y + (r.H-h)/2 + pv.pan.Y, W: w, H: h}
		pt.Clip(r, 0, func() { pt.Image(img, dst, ui.FillBox) })
	})
}

// currentZoom is the scale the image shows at: fitted, it is the fit's.
func (pv *preview) currentZoom() float32 {
	if pv.zoom != 0 {
		return pv.zoom
	}
	w, h := previewSize(pv.it)
	iw, ih := float32(max(1, pv.it.Meta.Width))/2, float32(max(1, pv.it.Meta.Height))/2
	return min(1, float32(w-16)/iw, float32(h-previewBar-previewFoot-16)/ih)
}

func (pv *preview) setZoom(z float32) { pv.zoom = max(0.1, min(8, z)) }

func (pv *preview) colorBody(c *ui.Context) {
	t := c.Theme()
	hex := validHex(pv.it.Meta.Color)
	var r, g, b int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	ui.Column(c).Fill().Padding(0, 16, 12, 16).Gap(12).Children(func() {
		ui.Box(c).Grow(1).Radius(10).Background(ui.Hex(hex)).Border(1, t.Border)
		for _, v := range [][2]string{
			{"HEX", strings.ToUpper(hex)},
			{"RGB", fmt.Sprintf("%d, %d, %d", r, g, b)},
		} {
			ui.Row(c.Key(v[0])).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v[0]).FontSize(12).Width(36).TextColor(t.TextMuted)
				ui.Text(c, v[1]).FontSize(13).Font("monospace").Selectable().Grow(1)
				if iconButton(c, icCopy, l10n.T("general.action.copy"), 13).Clicked() {
					mygo.Clipboard.WriteText(v[1])
				}
			})
		}
	})
}

func (pv *preview) footer(c *ui.Context) {
	t := c.Theme()
	it := pv.it
	ui.Row(c).Height(previewFoot).Shrink(0).PaddingX(12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Spacer(c)
		ui.Text(c, previewFooter(it, pv.doc)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Spacer(c)
		if it.Kind == store.KindFile && len(it.Meta.Paths) > 0 {
			if ui.Button(c, l10n.T("preview.reveal-in-finder.title")).Clicked() {
				mygo.Shell.ShowItemInFolder(it.Meta.Paths[0])
			}
		}
		if it.Kind == store.KindLink {
			if ui.Button(c, l10n.T("general.action.open")).Clicked() {
				_ = mygo.Shell.OpenExternal(it.Meta.URL)
			}
		}
		if it.Kind == store.KindImage && pv.showOCR {
			if ui.Button(c, l10n.T("general.action.copy")).Clicked() {
				mygo.Clipboard.WriteText(it.Meta.OCR)
			}
		}
	})
}

// previewFooter is the counts under a preview: "43 个字符 · 9 单词 · 1 行".
func previewFooter(it store.Item, doc *richtext.Document) string {
	switch it.Kind {
	case store.KindText:
		m := it.Meta
		if doc != nil {
			m = capture.TextMeta(doc.Text().PlainText())
		}
		return l10n.Chars(m.Chars) + " · " + l10n.Words(m.Words) + " · " + l10n.Lines(m.Lines)
	case store.KindImage:
		return fmt.Sprintf("%d × %d", it.Meta.Width, it.Meta.Height)
	case store.KindFile:
		name := l10n.T("general.multiple-files")
		if len(it.Meta.Paths) == 1 {
			name = filepath.Base(it.Meta.Paths[0])
		}
		if it.Meta.Size > 0 {
			return name + " · " + l10n.Bytes(it.Meta.Size)
		}
		return name
	case store.KindLink:
		if u, err := url.Parse(it.Meta.URL); err == nil {
			return u.Host
		}
	case store.KindColor:
		return l10n.T("general.color")
	}
	return ""
}

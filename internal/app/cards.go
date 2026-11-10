package app

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/store"
)

// strip is the row of cards, which builds only those in view.
func (p *panel) strip(c *ui.Context) {
	pl := pal(c.Theme())
	w, _ := c.Size()
	tips := p.tips()
	lead := p.leading()
	n := len(p.items)

	first := max(0, int((p.scroll.X-stripPadX-lead)/pitch)-2)
	last := min(n, int((p.scroll.X+w-lead)/pitch)+3)
	if first > last {
		first = last
	}
	// The quick paste numbers show while their modifier is held, on the
	// cards in view.
	qm := modName(p.a.core.set.Get().Shortcuts.QuickPasteMod)
	cmd := qm != 0 && c.Modifiers()&qm == qm
	vis := p.firstVisible()

	ui.ScrollHorizontal(c).TrackScroll(&p.scroll).Grow(1).Scrollbars(false).
		Padding(4, stripPadX, 0, stripPadX).Gap(cardGap).AlignItems(ui.Start).
		HandleInput(func(ev ui.InputEvent) bool {
			// A mouse wheel scrolls the strip sideways.
			if ev.Kind == ui.InputScroll && ev.DX == 0 && ev.Mods&ui.Shift == 0 {
				p.scroll.X += ev.DY
				return true
			}
			return false
		}).
		Children(func() {
			for _, tp := range tips {
				p.tipCard(c, tp)
			}
			if n == 0 {
				p.empty(c, w-lead)
				return
			}
			if first > 0 {
				ui.Box(c).Width(float32(first)*pitch - cardGap).Height(1).Shrink(0)
			}
			for i := first; i < last; i++ {
				badge := 0
				if cmd && i >= vis && i < vis+9 {
					badge = i - vis + 1
				}
				p.card(c, i, badge)
			}
			if last < n {
				ui.Box(c).Width(float32(n-last)*pitch - cardGap).Height(1).Shrink(0)
			}
		})
	_ = pl
}

func (p *panel) empty(c *ui.Context, w float32) {
	if !p.loaded {
		return
	}
	pl := pal(c.Theme())
	msg := l10n.T("general.history-empty")
	switch {
	case p.query != "":
		msg = l10n.T("general.nothing-found")
	case p.list != store.History:
		msg = l10n.T("general.pinboard-empty")
	}
	ui.Row(c).Width(max(cardW, w-2*stripPadX)).Height(cardH).Shrink(0).Center().Children(func() {
		ui.Text(c, msg).FontSize(15).FontWeight(500).TextColor(pl.muted)
	})
}

// headerStyle is the color of an item's header, and whether it shows the
// source app's icon: a pinned item takes its pinboard's color, any other
// its source app's.
func (p *panel) headerStyle(it store.Item) (bg string, icon *ui.Bitmap) {
	if it.ListID != store.History {
		if b := p.board(it.ListID); b != nil {
			return store.PinboardColors[b.Color%len(store.PinboardColors)], nil
		}
	}
	if it.AppID == selfBundleID {
		return p.a.selfColor, imgAppIconSmall
	}
	a, ok := p.a.core.app(it.AppID)
	if !ok {
		return "#8E8E93", imgUnknownApp
	}
	return a.Color, p.appIcon(a)
}

func (p *panel) appIcon(a store.App) *ui.Bitmap {
	if bm, ok := p.icons[a.BundleID]; ok {
		return bm
	}
	var bm *ui.Bitmap
	if len(a.Icon) > 0 {
		bm, _ = ui.DecodeBitmap(a.Icon)
	}
	if bm == nil {
		bm = imgUnknownApp
	}
	p.icons[a.BundleID] = bm
	return bm
}

func (p *panel) card(c *ui.Context, i, badge int) {
	it := p.items[i]
	pl := pal(c.Theme())
	selected := p.isPicked(i)
	bg, icon := p.headerStyle(it)
	fg := ui.Hex("#FFFFFF")
	if capture.IsLight(bg) {
		fg = ui.Hex("#1E1E1E")
	}

	card := ui.Column(c.Key(it.ID)).Size(cardW, cardH).Shrink(0).Radius(cardRadius).Background(pl.card).
		Drag(dragged{it.ID})
	if !p.noNativeDrag {
		// A system drag, which carries the card's content to other apps,
		// and the value above to the tabs and cards of this window.
		card.DragDataFrom(func() transfer.Data { return p.dragData(it) }, transfer.DragOptions{Done: p.dragEnded(it.ID)})
	}
	if card.Dragging() {
		card.Opacity(0.4)
	}
	dropHere := p.cardDrop(c, card, it)
	card.Bind(handleOf(p.cardH, it.ID))
	if selected {
		card.Shadow(0, 0, 0, ringW, pl.ring)
	} else {
		card.Shadow(0, 1, 4, 0, pl.shadow)
	}
	// Each part clips with the card's corners where it has them: on the
	// GPU a nested clip replaces the card's round one, so a part that
	// clipped square would square the card's corners.
	card.Children(func() {
		if dropHere {
			// Where the dragged card goes: before this one.
			ui.Box(c).Absolute().Left(-cardGap/2-2).Top(8).Size(4, cardH-16).Radius(2).Background(pl.ring)
		}
		ui.Column(c).Fill().Radius(cardRadius).Clip().Children(func() {
			p.header(c, it, bg, fg, icon)
			body := ui.Column(c).Grow(1).Clip()
			if it.Kind == store.KindColor { // no footer: the body ends the card
				body.Radius(0, 0, cardRadius, cardRadius)
			}
			body.Children(func() { p.body(c, it) })
			if it.Kind != store.KindColor {
				p.footer(c, it, badge)
			}
		})
	})
	if card.DoubleClicked() {
		p.pickOne(i)
		p.pasteSelected(false)
	} else if card.Clicked() {
		p.clickCard(i, card.ClickModifiers())
		p.rootH.Focus()
	}
	if card.RightClicked() && !p.isPicked(i) {
		p.pickOne(i) // a right click on a card outside the selection chooses it alone
	}
	card.ContextMenu(func(m *ui.Menu) { p.cardMenu(m, it) })
}

func (p *panel) header(c *ui.Context, it store.Item, bg string, fg ui.Color, icon *ui.Bitmap) {
	// The header clips the source app's icon, which is drawn larger
	// than the header and cuts at its edges, whatever margin the icon has.
	ui.Box(c).Height(headerH).Shrink(0).Background(ui.Hex(bg)).Radius(cardRadius, cardRadius, 0, 0).Clip().Children(func() {
		right := float32(14)
		if icon != nil {
			right = 64
			ui.Image(c, icon).Size(68, 68).Absolute().Top(-6).Right(-10)
		}
		ui.Column(c).Fill().Padding(9, right, 8, 14).Gap(1).Justify(ui.Center).Children(func() {
			if p.renaming == it.ID {
				in := ui.TextInputBase(c.Key("rename"), &p.renameText).FontSize(15).Bold().TextColor(fg).AutoFocus().
					OnTextKey(func(k ui.TextKey) bool {
						switch k.Key {
						case ui.KeyEnter:
							p.commitRename()
							return true
						case ui.KeyEscape:
							p.renaming = 0
							p.rootH.Focus()
							return true
						}
						return false
					})
				if focused := in.Focused(); !focused && p.renameWasFocused {
					p.commitRename()
				} else {
					p.renameWasFocused = focused
				}
			} else {
				ui.Text(c, itemTitle(it)).FontSize(15).Bold().TextColor(fg).SingleLine()
			}
			if it.ListID == store.History || p.list == store.History {
				ui.Text(c, l10n.Ago(it.Copied, c.Now())).FontSize(12).TextColor(fg.Alpha(0.75)).SingleLine()
			}
		})
	})
	if p.renaming != it.ID {
		c.After(timeTick(it.Copied, c.Now()))
	}
}

func (p *panel) body(c *ui.Context, it store.Item) {
	pl := pal(c.Theme())
	switch it.Kind {
	case store.KindText:
		ui.Text(c, previewText(it.Text)).Padding(10, 14, 0, 14).FontSize(13).LineHeight(1.3).
			TextColor(pl.cardText).MaxLines(8)
	case store.KindLink:
		p.linkBody(c, it)
	case store.KindImage:
		p.imageBody(c, it, true)
	case store.KindFile:
		p.fileBody(c, it)
	case store.KindColor:
		col := ui.Hex(validHex(it.Meta.Color))
		txt := ui.Hex("#FFFFFF")
		if capture.IsLight(validHex(it.Meta.Color)[:7]) {
			txt = ui.Hex("#1E1E1E")
		}
		ui.Column(c).Fill().Background(col).Radius(0, 0, cardRadius, cardRadius).Center().Children(func() {
			ui.Text(c, it.Meta.Color).FontSize(18).FontWeight(600).TextColor(txt)
		})
	default:
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Icon(c, icWarning).FontSize(30).TextColor(pl.muted)
		})
	}
}

func (p *panel) linkBody(c *ui.Context, it store.Item) {
	pl := pal(c.Theme())
	thumb := p.thumb(it)
	title := it.Meta.LinkTitle
	ui.Column(c).Fill().Children(func() {
		if thumb != nil {
			ui.Image(c, thumb).Height(108).FillWidth().Fit(ui.Cover).Shrink(0)
		}
		ui.Column(c).Padding(10, 14, 0, 14).Gap(4).Children(func() {
			if title != "" {
				lines := 2
				if thumb == nil {
					lines = 3
				}
				ui.Text(c, title).FontSize(13).Bold().TextColor(pl.cardText).MaxLines(lines)
			}
			if d := it.Meta.LinkDesc; d != "" && thumb == nil {
				ui.Text(c, d).FontSize(12).TextColor(pl.muted).MaxLines(4)
			}
			if title == "" {
				ui.Text(c, it.Meta.URL).FontSize(13).TextColor(pl.cardText).MaxLines(6)
			}
		})
	})
}

func (p *panel) imageBody(c *ui.Context, it store.Item, checker bool) {
	img := p.thumb(it)
	ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
		if checker {
			drawChecker(pt, r, c.Theme().Dark)
		}
		if img != nil {
			inset := ui.Rect{X: r.X + 10, Y: r.Y + 10, W: r.W - 20, H: r.H - 10}
			pt.Image(img, inset, ui.Contain)
		}
	})
}

func (p *panel) fileBody(c *ui.Context, it store.Item) {
	if len(it.Meta.Paths) == 1 && it.Meta.Width > 0 {
		p.imageBody(c, it, true)
		return
	}
	thumb := p.thumb(it)
	ui.Column(c).Fill().Center().Children(func() {
		switch {
		case len(it.Meta.Paths) > 1:
			ui.Image(c, icDocs).Size(76, 82)
		case thumb != nil:
			ui.Image(c, thumb).Size(96, 96)
		default:
			ui.Image(c, icDoc).Size(64, 80)
		}
	})
}

func (p *panel) footer(c *ui.Context, it store.Item, badge int) {
	pl := pal(c.Theme())
	label := footerLabel(it)
	ui.Box(c).Height(footerH).Shrink(0).Children(func() {
		ui.Row(c).Fill().Center().PaddingX(44).Children(func() {
			if label != "" {
				ui.Text(c, label).FontSize(12).TextColor(pl.muted).SingleLine()
			}
		})
		if badge > 0 {
			ui.Row(c).Absolute().Right(8).Top(5).Height(20).PaddingX(6).Radius(5).Background(pl.badge).Center().Children(func() {
				ui.Textf(c, "%s%d", modGlyphs(modName(p.a.core.set.Get().Shortcuts.QuickPasteMod)), badge).FontSize(12).FontWeight(500).TextColor(pl.badgeText)
			})
		}
	})
}

func (p *panel) cardMenu(m *ui.Menu, it store.Item) {
	if p.multi() {
		p.selectionMenu(m)
		return
	}
	plainable := it.Kind == store.KindText || it.Kind == store.KindLink || it.Kind == store.KindColor
	if m.Item(l10n.F("general.action.paste-to", p.pasteTargetName())).Shortcut(0, ui.KeyEnter).Chosen() {
		p.pasteSelected(false)
	}
	if plainable && it.Meta.Rich {
		if m.Item(l10n.T("general.action.paste-as-plain-text")).Shortcut(ui.Shift, ui.KeyEnter).Chosen() {
			p.pasteSelected(true)
		}
	}
	if m.Item(l10n.T("general.action.copy")).Shortcut(ui.Super, ui.KeyC).Chosen() {
		p.copySelected(false)
	}
	if plainable && (it.Meta.Rich || it.Kind != store.KindText) {
		if m.Item(l10n.T("general.action.copy-as-plain-text")).Shortcut(ui.Super|ui.Shift|ui.Alt, ui.KeyC).Chosen() {
			p.copySelected(true)
		}
	}
	switch it.Kind {
	case store.KindText:
		if m.Item(l10n.T("general.action.edit")).Shortcut(ui.Super, ui.KeyE).Chosen() {
			p.a.openEditor(it)
		}
	case store.KindLink:
		if m.Item(l10n.T("general.action.open")).Shortcut(ui.Super, ui.KeyO).Chosen() {
			_ = mygo.Shell.OpenExternal(it.Meta.URL)
		}
		p.openWithMenu(m, it.Meta.URL, false)
	case store.KindFile:
		if len(it.Meta.Paths) == 1 {
			if m.Item(l10n.T("general.action.open")).Shortcut(ui.Super, ui.KeyO).Chosen() {
				_ = mygo.Shell.OpenPath(it.Meta.Paths[0])
			}
			p.openWithMenu(m, it.Meta.Paths[0], true)
		}
		if m.Item(l10n.T("general.action.reveal-in-finder")).Chosen() && len(it.Meta.Paths) > 0 {
			mygo.Shell.ShowItemInFolder(it.Meta.Paths[0])
		}
	case store.KindImage:
		ocr := it.Meta.OCR
		if m.Item(l10n.T("general.ocr.copy")).Disabled(ocr == "").Chosen() {
			mygo.Clipboard.WriteText(ocr)
		}
	}
	m.Separator()
	if m.Item(l10n.T("general.action.rename")).Shortcut(ui.Super, ui.KeyR).Chosen() {
		p.startRename(it)
	}
	if m.Item(l10n.T("general.action.duplicate")).Shortcut(ui.Super, ui.KeyD).Chosen() {
		p.duplicate(it)
	}
	if m.Item(l10n.T("general.action.delete")).Shortcut(0, ui.KeyBackspace).Chosen() {
		p.delete(it)
	}
	m.Separator()
	m.Submenu(l10n.T("general.action.pin"), func(m *ui.Menu) {
		for _, b := range p.pinboards {
			if m.Item(b.Name).Radio(it.ListID == b.ID).Chosen() && it.ListID != b.ID {
				p.pin(it, b.ID)
			}
		}
		if len(p.pinboards) > 0 {
			m.Separator()
		}
		if m.Item(l10n.T("general.action.create-pinboard") + "…").Chosen() {
			pin := it
			p.newPinboard(&pin)
		}
	})
	if it.ListID != store.History {
		if m.Item(l10n.T("general.action.unpin")).Chosen() {
			p.pin(it, store.History)
		}
	}
	m.Separator()
	if m.Item(l10n.T("general.action.preview")).Shortcut(0, ui.KeySpace).Chosen() {
		p.a.openPreview(it)
	}
	if m.Item(l10n.T("general.action.select-all")).Shortcut(ui.Super, ui.KeyA).Chosen() {
		p.pickAll()
	}
}

// selectionMenu is the menu of several chosen cards: what acts on all.
func (p *panel) selectionMenu(m *ui.Menu) {
	n := len(p.selection())
	m.Item(l10n.F("general.selected-format", fmt.Sprint(n))).Disabled(true)
	m.Separator()
	if m.Item(l10n.F("general.action.paste-to", p.pasteTargetName())).Shortcut(0, ui.KeyEnter).Chosen() {
		p.pasteSelected(false)
	}
	if m.Item(l10n.T("general.action.paste-as-plain-text")).Shortcut(ui.Shift, ui.KeyEnter).Chosen() {
		p.pasteSelected(true)
	}
	if m.Item(l10n.T("general.action.copy")).Shortcut(ui.Super, ui.KeyC).Chosen() {
		p.copySelected(false)
	}
	m.Separator()
	if m.Item(l10n.T("general.action.delete")+"…").Shortcut(0, ui.KeyBackspace).Chosen() {
		p.deleteSelection()
	}
	m.Submenu(l10n.T("general.action.pin"), func(m *ui.Menu) {
		for _, b := range p.pinboards {
			if m.Item(b.Name).Chosen() {
				p.pinSelection(b.ID)
			}
		}
		if len(p.pinboards) > 0 {
			m.Separator()
		}
		if m.Item(l10n.T("general.action.unpin")).Chosen() {
			p.pinSelection(store.History)
		}
	})
	m.Separator()
	if m.Item(l10n.T("general.action.select-all")).Shortcut(ui.Super, ui.KeyA).Chosen() {
		p.pickAll()
	}
	if m.Item(l10n.T("general.action.deselect-all")).Chosen() {
		p.pickNone()
	}
}

// thumb returns an item's decoded preview, loading it the first time a
// card shows it.
func (p *panel) thumb(it store.Item) *ui.Bitmap {
	stamp := fmt.Sprint(it.Meta.LinkFetched, it.Meta.Width, it.Checksum)
	t := p.thumbs[it.ID]
	if t != nil && (t.stamp == stamp || t.loading) {
		return t.bm
	}
	t = &thumb{loading: true, stamp: stamp}
	p.thumbs[it.ID] = t
	id := it.ID
	go func() {
		b, err := p.a.core.st.Preview(context.Background(), id)
		var bm *ui.Bitmap
		if err == nil && len(b) > 0 {
			bm, _ = ui.DecodeBitmap(b)
		}
		p.update(func() {
			t.bm, t.loading = bm, false
		})
	}()
	return nil
}

// pruneThumbs forgets the previews of cards far from view.
func (p *panel) pruneThumbs() {
	if len(p.thumbs) < 200 {
		return
	}
	keep := map[int64]bool{}
	for i := max(0, p.sel-60); i < min(len(p.items), p.sel+60); i++ {
		keep[p.items[i].ID] = true
	}
	for id := range p.thumbs {
		if !keep[id] {
			delete(p.thumbs, id)
		}
	}
}

// timeTick is when a card's "n minutes ago" next changes.
func timeTick(t, now time.Time) time.Duration {
	d := now.Sub(t)
	switch {
	case d < time.Hour:
		return time.Minute - d%time.Minute + 50*time.Millisecond
	case d < 24*time.Hour:
		return time.Hour - d%time.Hour + 50*time.Millisecond
	}
	return time.Hour
}

// openWithMenu adds "Open With ▸", the apps that open a file or a URL
// besides the default one, which Open already is.
func (p *panel) openWithMenu(m *ui.Menu, target string, file bool) {
	apps := p.openers(target, file)
	if len(apps) < 2 {
		return
	}
	m.Submenu(l10n.T("general.action.open-with-menu"), func(m *ui.Menu) {
		for i, o := range apps {
			label := o.Name
			if i == 0 {
				label = l10n.F("general.action.open-default", o.Name)
			}
			if m.Item(label).Chosen() {
				if !macos.OpenWith(target, file, o.Path) {
					log.Printf("open %s with %s failed", target, o.Name)
				}
				p.hide()
			}
		}
	})
}

// openers lists the apps of a file or a URL, kept for each: the menu
// builds again in the frame after a choice.
func (p *panel) openers(target string, file bool) []macos.Opener {
	key := target
	if !file {
		if u, err := url.Parse(target); err == nil {
			key = u.Scheme + ":"
		}
	} else {
		key = strings.ToLower(filepath.Ext(target))
	}
	if o, ok := p.openerCache[key]; ok {
		return o
	}
	o := macos.OpenersOf(target, file)
	p.openerCache[key] = o
	return o
}

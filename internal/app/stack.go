package app

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// stack is Arilo Stack: while its palette shows,
// what the user copies piles up in it, and each ⌘V in any app pastes the
// next item, first copied first (or last first), until it is empty. It is
// read and changed on the main thread.
type stack struct {
	stackQueue
	a      *arilo
	win    *mygo.Window
	thumbs map[int64]*ui.Bitmap
	stop   func() // stops watching ⌘V
}

// Geometry of the Stack palette: 264 wide, a 32-point
// title, rows of 32.
const (
	stackW      = 264
	stackTitleH = 36
	stackRowH   = 34
	stackEmptyH = 76
	stackMaxRow = 10
)

func (a *arilo) toggleStack() {
	if a.stack != nil && a.stack.win != nil && a.stack.win.IsVisible() {
		a.stack.close()
		return
	}
	a.openStack()
}

func (a *arilo) openStack() {
	if a.stack == nil {
		a.stack = &stack{a: a, thumbs: map[int64]*ui.Bitmap{}}
	}
	s := a.stack
	if s.win == nil {
		// Saved window state overrides these defaults after the first use.
		work := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
		s.win = mygo.NewWindow(mygo.WindowOptions{
			Title: l10n.T("general.paste-stack"), Width: stackW, Height: stackEmptyH,
			X: work.X + max(0, work.Width-stackW-24), Y: work.Y + 24,
			Panel: true, Hidden: true, Frameless: true, Transparent: true, Vibrancy: mygo.VibrancyHUD,
			CornerRadius: 12, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
			StateKey: "stack",
			Content:  ui.View(s.view),
		})
		s.win.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting {
				e.PreventDefault()
				s.close()
			}
		})
		macos.MakeFloatingPalette(s.win.NativeHandle())
	}
	a.panel.hide()
	s.reset()
	s.resize()
	s.win.ShowInactive()
	s.refreshAccess()
}

// refreshAccess also runs after the user returns from System Settings,
// so a palette opened before authorization need not be reopened.
func (s *stack) refreshAccess() {
	if !s.open() {
		return
	}
	if macos.IsTrusted() {
		if s.stop == nil {
			s.stop = macos.WatchPaste(s.pasted)
		}
	} else if s.stop != nil {
		s.stop()
		s.stop = nil
	}
	s.resize()
	s.win.Invalidate()
}

func (s *stack) close() {
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
	s.reset()
	if s.win != nil {
		s.win.Hide()
	}
}

func (s *stack) open() bool { return s != nil && s.win != nil && s.win.IsVisible() }

func (s *stack) lifo() bool { return s.a.core.set.Get().StackDirection == 1 }

// next is the index of the item the next ⌘V pastes.
func (s *stack) next() int {
	if s.lifo() {
		return len(s.items) - 1
	}
	return 0
}

// recorded adds a copy to the stack and puts the item to paste next on
// the clipboard, which a copy replaced.
func (s *stack) recorded(id int64) {
	if !s.open() {
		return
	}
	ticket := s.reserve()
	go func() {
		it, ok, err := s.a.core.st.Item(context.Background(), id)
		if err != nil || !ok {
			return
		}
		s.win.Update(func() {
			if !s.open() || !s.accept(ticket, it) {
				return
			}
			s.resize()
			if !s.lifo() && len(s.items) > 1 {
				s.putNext()
			}
		})
	}()
}

// pasted hears a ⌘V of the user's in another app: the item on the
// clipboard is pasted, and the next one goes there once the app has read
// it.
func (s *stack) pasted() {
	if !s.open() || len(s.items) == 0 || macos.PressedRecently(400*time.Millisecond) {
		return
	}
	ticket := s.items[s.next()].ticket
	go func() {
		time.Sleep(160 * time.Millisecond) // the app reads the pasteboard as it handles the key
		s.win.Update(func() {
			if !s.take(ticket) {
				return
			}
			s.resize()
			if s.a.core.set.Get().SoundEffects {
				playSound("Paste")
			}
			if len(s.items) > 0 {
				s.putNext()
			}
		})
	}()
}

// putNext puts the item to paste next on the clipboard.
func (s *stack) putNext() {
	it := s.items[s.next()].Item
	go func() {
		if err := s.a.core.writeQuiet(context.Background(), it); err != nil {
			log.Print("stack: ", err)
		}
	}()
}

func (s *stack) remove(i int) {
	if i < 0 || i >= len(s.items) {
		return
	}
	wasNext := i == s.next()
	s.take(s.items[i].ticket)
	s.resize()
	if wasNext && len(s.items) > 0 {
		s.putNext()
	}
}

func (s *stack) toggleDirection() {
	if err := s.a.core.set.Update(func(st *settings.Settings) { st.StackDirection = 1 - st.StackDirection }); err != nil {
		log.Print("settings: ", err)
	}
	if len(s.items) > 0 {
		s.putNext()
	}
}

// resize fits the palette to its rows, keeping its top where it is.
func (s *stack) resize() {
	if s.win == nil {
		return
	}
	h := stackEmptyH
	if n := len(s.items); n > 0 {
		h = stackTitleH + min(n, stackMaxRow)*stackRowH + 10
		if !macos.IsTrusted() {
			h += stackEmptyH - stackTitleH
		}
	}
	b := s.win.Bounds()
	if b.Height != h {
		s.win.SetBounds(mygo.Rectangle{X: b.X, Y: b.Y, Width: stackW, Height: h})
	}
}

func (s *stack) view(c *ui.Context) {
	t := c.Theme()
	removeAt := -1
	if !c.Vibrancy() {
		c.Root().Background(pal(t).panel)
	}
	ui.Column(c).Fill().Children(func() {
		s.titleBar(c)
		if len(s.items) == 0 {
			s.empty(c)
			return
		}
		if !macos.IsTrusted() {
			ui.Box(c).Height(stackEmptyH - stackTitleH).Shrink(0).Children(func() { s.empty(c) })
		}
		ui.Scroll(c).Grow(1).Padding(0, 6, 6, 6).Children(func() {
			ui.Column(c).Gap(0).Children(func() {
				// The next to paste on top, in the order they paste.
				for k := range s.items {
					i := k
					if s.lifo() {
						i = len(s.items) - 1 - k
					}
					if s.row(c, s.items[i].Item, i, k == 0) {
						removeAt = i
					}
				}
			})
		})
	})
	// Finish building all rows before changing the slice they iterate.
	if removeAt >= 0 {
		s.remove(removeAt)
		c.Invalidate()
	}
}

func (s *stack) titleBar(c *ui.Context) {
	t := c.Theme()
	fg := t.Text.Alpha(0.85)
	ui.Box(c).Height(stackTitleH).Shrink(0).DragWindow().Children(func() {
		ui.Row(c).Fill().Center().Children(func() {
			ui.Text(c, l10n.T("general.paste-stack")).FontSize(13).Bold().TextColor(fg)
		})
		x := ui.ButtonBase(c).Absolute().Left(10).Top(9).Size(18, 18).Radius(9).Background(t.Text.Alpha(0.7)).
			Label(l10n.T("general.action.cancel")).Cursor(ui.CursorPointer)
		x.Children(func() {
			ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icClose).FontSize(10).TextColor(t.Background) })
		})
		if x.Clicked() {
			s.close()
		}
		dir := ui.ButtonBase(c).Absolute().Right(10).Top(9).Size(22, 18).Label(l10n.T("general.stack.direction")).
			Tooltip(s.directionTip()).Cursor(ui.CursorPointer)
		dir.Children(func() { s.directionIcon(c, fg) })
		if dir.Clicked() {
			s.toggleDirection()
		}
	})
}

func (s *stack) directionTip() string {
	if s.lifo() {
		return l10n.T("general.stack.lifo")
	}
	return l10n.T("general.stack.fifo")
}

// directionIcon shows the order: an up and a down arrow.
func (s *stack) directionIcon(c *ui.Context, fg ui.Color) {
	up, down := fg.Alpha(0.35), fg
	if s.lifo() {
		up, down = fg, fg.Alpha(0.35)
	}
	ui.Row(c).Fill().Center().Gap(0).Children(func() {
		ui.Icon(c, icArrowUp).FontSize(15).TextColor(up)
		ui.Icon(c, icArrowDown).FontSize(15).TextColor(down).Margin(0, 0, 0, -5)
	})
}

func (s *stack) empty(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Padding(0, 16, 6, 16).Children(func() {
		if !macos.IsTrusted() {
			b := ui.ButtonBase(c.Key("ax")).Cursor(ui.CursorPointer).Label(l10n.T("general.stack.needs-access"))
			b.Children(func() {
				ui.Text(c, l10n.T("general.stack.needs-access")).FontSize(12).TextColor(t.Accent).TextAlign(ui.Center)
			})
			if b.Clicked() {
				s.a.askAccessibility()
			}
			return
		}
		ui.Text(c, l10n.T("general.paste-stack.empty")).FontSize(14).TextColor(t.TextMuted)
	})
}

func (s *stack) row(c *ui.Context, it store.Item, at int, next bool) bool {
	t := c.Theme()
	remove := false
	// History deduplicates content, but the same item may occur in the
	// stack several times. Each occurrence needs its own row and removal.
	r := ui.Row(c.Key(s.items[at].ticket)).Height(stackRowH).Radius(7).PaddingX(8).Gap(8).AlignItems(ui.Center)
	fg := t.Text
	if next {
		r.Background(t.Accent)
		fg = t.AccentText
	} else if r.Hovered() {
		r.Background(t.Text.Alpha(0.06))
	}
	hovered := r.Hovered()
	r.Children(func() {
		s.icon(c, it, fg)
		ui.Text(c, stackLabel(it)).FontSize(13).TextColor(fg).SingleLine().Grow(1)
		if hovered {
			x := ui.ButtonBase(c).Size(16, 16).Radius(8).Background(fg.Alpha(0.2)).Label(l10n.T("general.action.remove"))
			x.Children(func() {
				ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icClose).FontSize(9).TextColor(fg) })
			})
			if x.Clicked() {
				remove = true
			}
		}
	})
	return remove
}

// icon is a row's picture: an image's thumbnail, or the kind's glyph.
func (s *stack) icon(c *ui.Context, it store.Item, fg ui.Color) {
	if it.Kind == store.KindImage || it.Kind == store.KindFile && it.Meta.Width > 0 {
		if bm := s.thumb(it); bm != nil {
			ui.Image(c, bm).Size(22, 22).Fit(ui.Cover).Radius(4)
			return
		}
	}
	if it.Kind == store.KindColor {
		ui.Box(c).Size(16, 16).Radius(4).Background(ui.Hex(validHex(it.Meta.Color))).Margin(0, 3)
		return
	}
	icon := icText
	switch it.Kind {
	case store.KindLink:
		icon = icLinkGlyph
	case store.KindFile:
		icon = icFinder
	case store.KindImage:
		icon = icImageGlyph
	case store.KindUnknown:
		icon = icWarning
	}
	ui.Icon(c, icon).FontSize(15).TextColor(fg.Alpha(0.8)).Width(22).TextAlign(ui.Center)
}

func (s *stack) thumb(it store.Item) *ui.Bitmap {
	if bm, ok := s.thumbs[it.ID]; ok {
		return bm
	}
	s.thumbs[it.ID] = nil
	go func() {
		b, err := s.a.core.st.Preview(context.Background(), it.ID)
		if err != nil || len(b) == 0 {
			return
		}
		if bm, err := ui.DecodeBitmap(b); err == nil {
			s.win.Update(func() { s.thumbs[it.ID] = bm })
		}
	}()
	return nil
}

// stackLabel is what a row says of its item: a text's first line, a
// page's title, a file's name.
func stackLabel(it store.Item) string {
	if it.Title != "" {
		return it.Title
	}
	switch it.Kind {
	case store.KindText:
		for _, line := range strings.Split(it.Text, "\n") {
			if l := strings.TrimSpace(line); l != "" {
				return l
			}
		}
	case store.KindLink:
		if it.Meta.LinkTitle != "" {
			return it.Meta.LinkTitle
		}
		return it.Meta.URL
	case store.KindFile:
		if len(it.Meta.Paths) == 1 {
			return filepath.Base(it.Meta.Paths[0])
		}
		return l10n.Files(len(it.Meta.Paths))
	case store.KindImage:
		return footerLabel(it)
	case store.KindColor:
		return it.Meta.Color
	}
	return kindTitle(it)
}

package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/store"
)

func (p *panel) toolbar(c *ui.Context) {
	pl := pal(c.Theme())
	ui.Row(c).Height(toolbarH).PaddingX(16).Shrink(0).Children(func() {
		// Left: the paused indicator, and how many cards are chosen.
		ui.Row(c).Width(200).Gap(8).AlignItems(ui.Center).Children(func() {
			if paused, until := p.a.core.paused(); paused {
				pb := iconButton(c, icPause, pausedLabel(until), 13)
				if pb.Clicked() {
					p.a.togglePause()
				}
			}
			if label := p.pickedLabel(); label != "" {
				pl := pal(c.Theme())
				chip := ui.ButtonBase(c.Key("picked")).Height(24).PaddingX(10).Radius(12).Background(pl.ring).
					Label(l10n.T("general.action.deselect-all")).Tooltip(l10n.T("general.action.deselect-all"))
				chip.Children(func() {
					ui.Row(c).FillHeight().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
						ui.Icon(c, icClose).FontSize(10).TextColor(ui.Hex("#FFFFFF"))
					})
				})
				if chip.Clicked() {
					p.pickNone()
				}
			}
		})
		ui.Spacer(c)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			p.search(c)
			p.tabs(c)
			if iconButton(c, icPlus, l10n.T("general.action.create-pinboard"), 15).Clicked() {
				p.newPinboard(nil)
			}
		})
		ui.Spacer(c)
		ui.Row(c).Width(200).Justify(ui.End).Children(func() {
			iconButton(c, icMore, l10n.T("general.settings"), 16).Menu(p.moreMenu)
		})
	})
	_ = pl
}

func (p *panel) search(c *ui.Context) {
	pl := pal(c.Theme())
	if !p.searching {
		if iconButton(c, icSearch, l10n.T("general.search"), 15).Clicked() {
			p.searching = true
			p.searchH.Focus()
		}
		return
	}
	ui.Row(c).Width(260).Height(30).Radius(8).PaddingX(8).Gap(6).AlignItems(ui.Center).
		Background(pl.card.Alpha(0.75)).Border(2, pl.ring).Children(func() {
		ui.Icon(c, icSearch).FontSize(13).TextColor(pl.muted)
		in := ui.TextInputBase(c.Key("search"), &p.query).Bind(&p.searchH).Grow(1).FontSize(14).
			TextColor(pl.cardText).Placeholder(l10n.T("general.search.placeholder")).Label(l10n.T("general.search")).
			OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEnter:
					p.pasteSelected(k.Mods&ui.Shift != 0)
					return true
				case k.Key == ui.KeyDown || k.Key == ui.KeyUp:
					p.searchH.CancelFocus()
					p.rootH.Focus()
					return true
				case k.Key == ui.KeyEscape:
					if p.query != "" {
						k.SetText("")
						p.query = ""
						p.pickOne(0)
						p.reload()
					} else {
						p.searching = false
						p.rootH.Focus()
					}
					return true
				}
				return false
			})
		if in.Changed() {
			p.pickOne(0)
			p.scroll.X = 0
			p.reload()
		}
		if p.query != "" {
			x := ui.ButtonBase(c).Size(16, 16).Radius(8).Background(pl.muted.Alpha(0.6)).Label(l10n.T("general.action.remove"))
			x.Children(func() {
				ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icClose).FontSize(9).TextColor(pl.card) })
			})
			if x.Clicked() {
				p.query = ""
				p.pickOne(0)
				p.reload()
				p.searchH.Focus()
			}
		}
	})
}

func (p *panel) tabs(c *ui.Context) {
	p.tab(c, store.History, l10n.T("general.clipboard"), "")
	for _, b := range p.pinboards {
		p.tab(c, b.ID, b.Name, store.PinboardColors[b.Color%len(store.PinboardColors)])
	}
}

// tab is a pill naming a list: the clipboard with a clock, a pinboard with
// a dot of its color.
func (p *panel) tab(c *ui.Context, id int64, name, color string) {
	pl := pal(c.Theme())
	if id != store.History && p.renameBoard == id {
		ui.Row(c.Key(id)).Height(28).Radius(7).PaddingX(10).Gap(6).AlignItems(ui.Center).
			Background(pl.card).Border(2, pl.ring).Children(func() {
			ui.Box(c).Size(9, 9).Radius(5).Background(ui.Hex(color))
			in := ui.TextInputBase(c.Key("rename-board"), &p.boardText).Width(120).FontSize(14).FontWeight(500).
				TextColor(pl.cardText).AutoFocus().
				OnTextKey(func(k ui.TextKey) bool {
					switch k.Key {
					case ui.KeyEnter:
						p.commitBoardRename()
						return true
					case ui.KeyEscape:
						p.renameBoard = 0
						p.rootH.Focus()
						return true
					}
					return false
				})
			if focused := in.Focused(); !focused && p.boardWasFocused {
				p.commitBoardRename()
			} else {
				p.boardWasFocused = focused
			}
		})
		return
	}
	selected := p.list == id
	b := ui.ButtonBase(c.Key(id)).Height(28).Radius(7).PaddingX(10).Label(name).Cursor(ui.CursorPointer).
		Bind(handleOf(p.tabH, id))
	switch {
	case selected:
		b.Background(pl.tab)
	case b.Hovered():
		b.Background(pl.tabHover)
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).FillHeight().Children(func() {
			if color == "" {
				ui.Icon(c, icClock).FontSize(13).TextColor(pl.cardText.Alpha(0.8))
			} else {
				ui.Box(c).Size(9, 9).Radius(5).Background(ui.Hex(color))
			}
			ui.Text(c, name).FontSize(14).FontWeight(500).TextColor(pl.cardText).SingleLine().MaxWidth(180)
		})
	})
	if b.Clicked() {
		p.selectList(id)
	}
	p.tabDrop(c, b, id)
	if id == store.History {
		return
	}
	board := p.board(id)
	if board == nil {
		return
	}
	bb := *board
	b.ContextMenu(func(m *ui.Menu) {
		if m.Item(l10n.T("general.action.rename")).Chosen() {
			p.renameBoard, p.boardText = bb.ID, bb.Name
		}
		m.Submenu(l10n.T("general.pinboard-color"), func(m *ui.Menu) {
			for i, name := range colorNames {
				if m.Item(name).Radio(bb.Color == i).Chosen() {
					nb := bb
					nb.Color = i
					p.updatePinboard(nb)
				}
			}
		})
		m.Separator()
		if m.Item(l10n.T("general.action.delete") + "…").Chosen() {
			p.confirmDel = bb.ID
		}
	})
}

// colorNames name the pinboard colors in their menu.
var colorNames = []string{"红色", "橙色", "黄色", "绿色", "蓝色", "紫色", "粉色", "灰色"}

func (p *panel) commitBoardRename() {
	id := p.renameBoard
	p.renameBoard, p.boardWasFocused = 0, false
	p.rootH.Focus()
	b := p.board(id)
	if b == nil {
		return
	}
	nb := *b
	if name := strings.TrimSpace(p.boardText); name != "" && name != b.Name {
		nb.Name = name
		p.updatePinboard(nb)
	}
}

func (p *panel) moreMenu(m *ui.Menu) {
	if m.Item(l10n.T("general.about")).Chosen() {
		p.a.openAbout()
	}
	m.Separator()
	if m.Item(l10n.T("settings.shortcuts.activate-stack")).Chosen() {
		p.a.openStack()
	}
	if m.Item(l10n.T("general.new-text-item")).Shortcut(ui.Super, ui.KeyN).Chosen() {
		p.a.newTextItem()
	}
	if m.Item(l10n.T("general.settings")+"…").Shortcut(ui.Super, ui.KeyComma).Chosen() {
		p.a.openSettings()
	}
	m.Separator()
	paused, until := p.a.core.paused()
	label := l10n.T("general.action.pause")
	if paused {
		label = pausedLabel(until)
	}
	m.Submenu(label, func(m *ui.Menu) {
		if paused {
			if m.Item(l10n.T("general.action.resume")).Shortcut(ui.Super, ui.KeyT).Chosen() {
				p.a.resume()
			}
			m.Separator()
		}
		for _, d := range pauseDurations {
			if m.Item(l10n.F("general.action.pause-for", durationLabel(d))).Chosen() {
				p.a.pause(d)
			}
		}
		if m.Item(l10n.T("pause.until-resumed")).Chosen() {
			p.a.pause(0)
		}
	})
	m.Separator()
	if m.Item(l10n.T("general.quit")).Shortcut(ui.Super, ui.KeyQ).Chosen() {
		mygo.App.Quit()
	}
}

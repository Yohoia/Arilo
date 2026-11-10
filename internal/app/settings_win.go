package app

import (
	"context"
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
)

// settingsWin is the Settings window: General, Privacy and Shortcuts.
type settingsWin struct {
	a    *arilo
	win  *mygo.Window
	page string

	s       settings.Settings // what the controls show, saved on change
	login   bool
	trusted bool
	keep    float64 // the history slider, 0–4

	rec    map[string]*recorder
	icons  map[string]*ui.Bitmap // of ignored apps, by bundle ID
	ignSel string                // the ignored app chosen in the list
	err    string
}

func (a *arilo) openSettings() {
	a.panel.hide()
	if a.win.settings == nil {
		a.win.settings = newSettingsWin(a)
	}
	sw := a.win.settings
	sw.load()
	sw.win.Center()
	showWindow(sw.win)
}

func newSettingsWin(a *arilo) *settingsWin {
	sw := &settingsWin{a: a, page: "general", rec: map[string]*recorder{}, icons: map[string]*ui.Bitmap{}}
	sw.win = mygo.NewWindow(mygo.WindowOptions{
		Title: l10n.T("general.settings"), Width: 641, Height: 638,
		TitleBarStyle: mygo.TitleBarHidden, DisableResize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(sw.view),
	})
	sw.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			sw.win.Hide()
		}
	})
	// Permissions change in System Settings: read them again on return.
	sw.win.OnFocus(func() {
		sw.trusted = macos.IsTrusted()
		sw.login = mygo.App.OpenAtLogin()
	})
	return sw
}

func (sw *settingsWin) load() {
	sw.s = sw.a.core.set.Get()
	sw.login = mygo.App.OpenAtLogin()
	sw.trusted = macos.IsTrusted()
	sw.keep = float64(sw.s.KeepHistory)
	sw.loadIcons()
}

// commit saves the settings the controls show and applies what changed.
func (sw *settingsWin) commit() {
	old := sw.a.core.set.Get()
	if err := sw.a.core.set.Set(sw.s); err != nil {
		log.Print("settings: ", err)
	}
	sw.a.applySettings(old, sw.s)
}

var (
	icGear     = svg(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`)
	icHand     = svg(`<path d="M18 11V6a2 2 0 0 0-4 0v5M14 10V4a2 2 0 0 0-4 0v6M10 10.5V6a2 2 0 0 0-4 0v8"/><path d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.9-6-2.4l-3.6-3.6a2 2 0 0 1 2.8-2.8L7 15"/>`)
	icKeyboard = svg(`<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M8 14h8"/>`)
	icMinus    = svg(`<path d="M5 12h14"/>`)
)

func (sw *settingsWin) view(c *ui.Context) {
	sp := setPal(c.Theme())
	if c.Shortcut(ui.Super, ui.KeyW) {
		sw.win.Hide()
	}
	c.Root().Background(sp.content)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		sw.sidebar(c)
		ui.Column(c).Grow(1).Children(func() {
			ui.Row(c).Height(52).PaddingX(24).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Text(c, sw.pageTitle()).FontSize(17).Bold()
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(4, 24, 24, 24).Gap(20).Children(func() {
					switch sw.page {
					case "general":
						sw.general(c)
					case "privacy":
						sw.privacy(c)
					case "shortcuts":
						sw.shortcuts(c)
					}
				})
			})
		})
	})
}

func (sw *settingsWin) pageTitle() string {
	switch sw.page {
	case "privacy":
		return l10n.T("settings.privacy.title")
	case "shortcuts":
		return l10n.T("settings.shortcuts.title")
	}
	return l10n.T("settings.general.title")
}

func (sw *settingsWin) sidebar(c *ui.Context) {
	sp := setPal(c.Theme())
	t := c.Theme()
	ui.Column(c).Width(200).Background(sp.sidebar).Padding(40, 10, 16, 10).Gap(2).DragWindow().Children(func() {
		ui.Row(c).Padding(4, 10, 20, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Image(c, imgAppIconSmall).Size(40, 40)
			ui.Text(c, "Arilo").FontSize(18).Bold()
		})
		for _, pg := range []struct {
			id   string
			icon *ui.SVG
			key  string
		}{
			{"general", icGear, "settings.general.title"},
			{"privacy", icHand, "settings.privacy.title"},
			{"shortcuts", icKeyboard, "settings.shortcuts.title"},
		} {
			on := sw.page == pg.id
			b := ui.ButtonBase(c.Key(pg.id)).Height(30).Radius(7).PaddingX(10).Label(l10n.T(pg.key))
			fg := t.Text
			if on {
				b.Background(sp.sel)
				fg = ui.Hex("#FFFFFF")
			}
			b.Children(func() {
				ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, pg.icon).FontSize(15).TextColor(fg)
					ui.Text(c, l10n.T(pg.key)).FontSize(13).TextColor(fg)
				})
			})
			if b.Clicked() {
				sw.page = pg.id
			}
		}
		ui.Spacer(c)
		ui.Text(c, l10n.F("general.version-format", appVersion())).FontSize(11).TextColor(t.TextMuted).Padding(0, 10)
	})
}

// group is a rounded card of settings rows, as System Settings' groups.
func group(c *ui.Context, title string, fn func()) {
	sp := setPal(c.Theme())
	ui.Column(c).Gap(8).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(13).Bold().Padding(0, 4)
		}
		ui.Column(c).Radius(10).Background(sp.group).Border(1, sp.line).Gap(1).Dividers(1, sp.line).Children(fn)
	})
}

// row is a setting: a label, a description below it, and a control at the
// end.
func row(c *ui.Context, label, detail string, control func()) {
	t := c.Theme()
	ui.Row(c).MinHeight(40).Padding(8, 12).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13)
			if detail != "" {
				ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted)
			}
		})
		if control != nil {
			control()
		}
	})
}

func (sw *settingsWin) toggle(c *ui.Context, key string, on *bool, label, detail string) {
	row(c, label, detail, func() {
		if ui.Switch(c.Key(key), on).Label(label).Changed() {
			sw.commit()
		}
	})
}

func (sw *settingsWin) general(c *ui.Context) {
	t := c.Theme()
	group(c, "", func() {
		row(c, l10n.T("settings.general.application.open-at-login"), "", func() {
			if ui.Switch(c.Key("login"), &sw.login).Label(l10n.T("settings.general.application.open-at-login")).Changed() {
				if err := mygo.App.SetOpenAtLogin(sw.login); err != nil {
					sw.login = !sw.login
					go mygo.Dialog.Error(l10n.T("general.error"), err.Error())
				}
			}
		})
		sw.toggle(c, "menubar", &sw.s.ShowInMenuBar, l10n.T("settings.general.application.menu-bar-icon"), "")
		sw.toggle(c, "sound", &sw.s.SoundEffects, l10n.T("settings.general.application.sound-effects"), "")
	})

	group(c, l10n.T("settings.general.paste-items.title"), func() {
		ui.Row(c).Padding(12).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Gap(10).Children(func() {
				target := sw.s.PasteTarget
				ui.RadioGroup(c.Key("target"), func() {
					ui.Radio(c, &target, settings.ToActiveApp, l10n.T("settings.general.paste-items.active-app.title"))
					ui.Text(c, l10n.T("settings.general.paste-items.active-app.info")).FontSize(11).TextColor(t.TextMuted).Margin(0, 0, 4, 24)
					ui.Radio(c, &target, settings.ToClipboard, l10n.T("settings.general.paste-items.clipboard.title"))
					ui.Text(c, l10n.T("settings.general.paste-items.clipboard.info")).FontSize(11).TextColor(t.TextMuted).Margin(0, 0, 4, 24)
				}).Label(l10n.T("settings.general.paste-items.title")).Gap(4)
				if target != sw.s.PasteTarget {
					sw.s.PasteTarget = target
					sw.commit()
				}
				if sw.s.PasteTarget == settings.ToActiveApp && !sw.trusted {
					ax := ui.ButtonBase(c.Key("ax")).AlignSelf(ui.Start).Cursor(ui.CursorPointer).Label(l10n.T("settings.general.paste-items.accessibility-access-request"))
					ax.Children(func() {
						ui.Text(c, l10n.T("settings.general.paste-items.accessibility-access-request")+" ›").FontSize(12).TextColor(t.Accent)
					})
					if ax.Clicked() {
						sw.a.askAccessibility()
					}
				}
				if ui.Checkbox(c.Key("plain"), &sw.s.AlwaysPlain, l10n.T("settings.general.paste-items.plain-text")).Changed() {
					sw.commit()
				}
			})
			img := imgCopyToApp
			switch {
			case sw.s.PasteTarget == settings.ToClipboard && t.Dark:
				img = imgCopyToClipDk
			case sw.s.PasteTarget == settings.ToClipboard:
				img = imgCopyToClip
			case t.Dark:
				img = imgCopyToAppDark
			}
			ui.Image(c, img).Size(96, 64).Shrink(0)
		})
	})

	group(c, l10n.T("settings.general.history.title"), func() {
		ui.Column(c).Padding(12, 16).Gap(4).Children(func() {
			keep := sw.keep
			if ui.StepSlider(c.Key("keep"), &keep, 0, 4, 1).Label(l10n.T("settings.general.history.title")).Changed() {
				sw.setRetention(settings.Retention(keep + 0.5))
			}
			// Labels as wide as labelW, spread so that their centers fall
			// on the ticks, which the slider insets by the knob's radius.
			const labelW, knob = 44, 10
			ui.Row(c).Justify(ui.SpaceBetween).Margin(0, -(labelW/2 - knob)).Children(func() {
				for _, k := range []string{"day", "week", "month", "year", "forever"} {
					ui.Text(c, l10n.T("settings.general.history."+k)).Width(labelW).TextAlign(ui.Center).FontSize(11).TextColor(t.TextMuted)
				}
			})
		})
		ui.Row(c).Padding(8, 12).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, l10n.T("general.action.erase-history")+"…").Clicked() {
				sw.eraseHistory()
			}
		})
	})
}

// setRetention changes how long the history keeps copies, asking first
// when a shorter one deletes some.
func (sw *settingsWin) setRetention(r settings.Retention) {
	r = max(settings.KeepDay, min(settings.KeepForever, r))
	sw.keep = float64(r)
	if r == sw.s.KeepHistory {
		return
	}
	apply := func() {
		sw.s.KeepHistory = r
		sw.keep = float64(r)
		sw.commit()
	}
	cutoff, limited := r.Cutoff(nowFunc())
	if !limited || r > sw.s.KeepHistory {
		apply()
		return
	}
	prev := sw.s.KeepHistory
	go func() {
		n, err := sw.a.core.st.CountOlder(context.Background(), cutoff)
		if err != nil || n == 0 {
			sw.win.Update(apply)
			return
		}
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: sw.win, Type: mygo.MessageWarning,
			Message: l10n.T("alert.reduce-history-limit.title"), Detail: l10n.T("alert.reduce-history-limit.text"),
			Buttons:       []string{l10n.T("general.action.cancel"), l10n.T("general.action.delete")},
			DefaultButton: 1, CancelButton: 0, DestructiveButtons: []int{1},
		})
		sw.win.Update(func() {
			if res.Button == 1 {
				apply()
			} else {
				sw.keep = float64(prev)
			}
		})
	}()
}

func (sw *settingsWin) eraseHistory() {
	go func() {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: sw.win, Type: mygo.MessageWarning,
			Message: l10n.T("alert.erase-history.title"), Detail: l10n.T("alert.erase-history.text"),
			Buttons:       []string{l10n.T("general.action.cancel"), l10n.T("general.action.erase")},
			DefaultButton: 1, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if res.Button != 1 {
			return
		}
		if err := sw.a.core.st.EraseHistory(context.Background()); err != nil {
			log.Print("erase: ", err)
		}
		sw.a.core.changed()
	}()
}

func (sw *settingsWin) privacy(c *ui.Context) {
	group(c, "", func() {
		sw.toggle(c, "screenshare", &sw.s.ShowDuringScreenSharing, l10n.T("settings.privacy.screensharing.title"), l10n.T("settings.privacy.screensharing.subtitle"))
		sw.toggle(c, "links", &sw.s.LinkPreviews, l10n.T("settings.privacy.link-preview.title"), l10n.T("settings.privacy.link-preview.subtitle"))
		sw.toggle(c, "confidential", &sw.s.IgnoreConfidential, l10n.T("settings.privacy.confidential-content.title"), l10n.T("settings.privacy.confidential-content.subtitle"))
		sw.toggle(c, "transient", &sw.s.IgnoreTransient, l10n.T("settings.privacy.autogenerated-content.title"), l10n.T("settings.privacy.autogenerated-content.subtitle"))
	})
	group(c, l10n.T("settings.privacy.applications-history.title"), func() {
		t := c.Theme()
		sp := setPal(t)
		ui.Column(c).Padding(10, 12, 4, 12).Children(func() {
			ui.Text(c, l10n.T("settings.privacy.applications-history.subtitle")).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Column(c).Margin(4, 12, 0, 12).MinHeight(120).Radius(6).Border(1, sp.line).Background(t.Background).Padding(4).Children(func() {
			if len(sw.s.IgnoredApps) == 0 {
				ui.Row(c).Height(110).Center().Children(func() {
					ui.Text(c, l10n.T("settings.privacy.applications-history.empty")).FontSize(12).TextColor(t.TextMuted)
				})
			}
			for _, app := range sw.s.IgnoredApps {
				on := sw.ignSel == app.BundleID
				r := ui.ButtonBase(c.Key(app.BundleID)).Height(28).Radius(5).PaddingX(6).Label(app.Name)
				fg := t.Text
				if on {
					r.Background(sp.sel)
					fg = ui.Hex("#FFFFFF")
				}
				r.Children(func() {
					ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
						if icon := sw.icons[app.BundleID]; icon != nil {
							ui.Image(c, icon).Size(20, 20)
						} else {
							ui.Box(c).Size(20, 20)
						}
						ui.Text(c, app.Name).FontSize(13).TextColor(fg).SingleLine()
					})
				})
				if r.Clicked() {
					sw.ignSel = app.BundleID
				}
			}
		})
		ui.Row(c).Padding(6, 12, 10, 12).Gap(4).Children(func() {
			if iconButtonPlain(c, icPlus, l10n.T("settings.ignore-apps.add")).Clicked() {
				sw.addIgnored()
			}
			if iconButtonPlain(c, icMinus, l10n.T("settings.ignore-apps.remove")).Disabled(sw.ignSel == "").Clicked() {
				sw.s.IgnoredApps = slices.DeleteFunc(sw.s.IgnoredApps, func(a settings.IgnoredApp) bool { return a.BundleID == sw.ignSel })
				sw.ignSel = ""
				sw.commit()
			}
		})
	})
}

// addIgnored picks apps to ignore. A filter of "app" would gray out app
// bundles (their type is not an application file's), so the dialog takes
// any file and keeps the apps.
func (sw *settingsWin) addIgnored() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: sw.win, Title: l10n.T("settings.privacy.applications-history.title"),
			DefaultPath: "/Applications", ButtonLabel: l10n.T("general.action.add"), Multiple: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		var add []settings.IgnoredApp
		for _, p := range paths {
			if !strings.HasSuffix(p, ".app") {
				continue
			}
			if id, name, ok := macos.BundleInfo(p); ok {
				add = append(add, settings.IgnoredApp{BundleID: id, Name: name})
			}
		}
		sw.win.Update(func() {
			for _, a := range add {
				if !sw.s.IsIgnored(a.BundleID) {
					sw.s.IgnoredApps = append(sw.s.IgnoredApps, a)
				}
			}
			sw.commit()
			sw.loadIcons()
		})
	}()
}

// loadIcons draws the icons of the ignored apps, off the main thread.
func (sw *settingsWin) loadIcons() {
	for _, app := range sw.s.IgnoredApps {
		if _, ok := sw.icons[app.BundleID]; ok {
			continue
		}
		sw.icons[app.BundleID] = nil
		id := app.BundleID
		go func() {
			path := macos.AppPath(id)
			if path == "" {
				return
			}
			png, err := fileIcon(path, 40)
			if err != nil {
				return
			}
			bm, err := ui.DecodeBitmap(png)
			if err != nil {
				return
			}
			sw.win.Update(func() { sw.icons[id] = bm })
		}()
	}
}

func (sw *settingsWin) recorder(key string) *recorder {
	r := sw.rec[key]
	if r == nil {
		r = &recorder{}
		sw.rec[key] = r
	}
	return r
}

func (sw *settingsWin) shortcutRow(c *ui.Context, key, label string, value *string) {
	r := sw.recorder(key)
	row(c, label, r.err, func() {
		if v, changed := shortcutField(c.Key(key), r, *value); changed {
			*value = v
			sw.commit()
		}
	})
}

// modifiers that Quick Paste and plain text can be held with.
var quickMods = []string{"Cmd", "Alt", "Ctrl"}
var plainMods = []string{"Shift", "Alt"}

func (sw *settingsWin) shortcuts(c *ui.Context) {
	sc := &sw.s.Shortcuts
	group(c, "", func() {
		sw.shortcutRow(c, "activate", l10n.T("settings.shortcuts.activate"), &sc.Activate)
		sw.shortcutRow(c, "stack", l10n.T("settings.shortcuts.activate-stack"), &sc.PasteStack)
		sw.shortcutRow(c, "next", l10n.T("settings.shortcuts.next-pinboard"), &sc.NextPinboard)
		sw.shortcutRow(c, "prev", l10n.T("settings.shortcuts.previous-pinboard"), &sc.PrevPinboard)
	})
	group(c, "", func() {
		row(c, l10n.T("settings.shortcuts.quick-paste"), l10n.F("settings.shortcuts.quick-paste.modifier", modGlyphs(modName(sc.QuickPasteMod))), func() {
			sw.modSelect(c, "quick", &sc.QuickPasteMod, quickMods)
		})
		row(c, l10n.T("settings.shortcuts.plain-text"), l10n.F("settings.shortcuts.plain-text.modifier", modGlyphs(modName(sc.PlainTextMod))), func() {
			sw.modSelect(c, "plain", &sc.PlainTextMod, plainMods)
		})
	})
	ui.Row(c).Children(func() {
		ui.Spacer(c)
		if ui.Button(c, l10n.T("settings.shortcuts.reset-shortcuts")+"…").Clicked() {
			go func() {
				res, _ := mygo.Dialog.Message(mygo.MessageOptions{
					Parent: sw.win, Type: mygo.MessageWarning, Message: l10n.T("settings.shortcuts.reset-shortcuts-confirmation"),
					Buttons:       []string{l10n.T("general.action.cancel"), l10n.T("general.action.reset")},
					DefaultButton: 1, CancelButton: 0,
				})
				if res.Button == 1 {
					sw.win.Update(func() {
						sw.s.Shortcuts = settings.DefaultShortcuts
						sw.commit()
					})
				}
			}()
		}
	})
}

// modSelect chooses a modifier, shown as its glyph and name.
func (sw *settingsWin) modSelect(c *ui.Context, key string, value *string, mods []string) {
	labels := make([]string, len(mods))
	cur := ""
	for i, m := range mods {
		labels[i] = modGlyphs(modName(m)) + " " + m
		if m == *value {
			cur = labels[i]
		}
	}
	chosen := cur
	if ui.Select(c.Key(key), &chosen, labels).Width(120).Changed() && chosen != cur {
		*value = mods[slices.Index(labels, chosen)]
		sw.commit()
	}
}

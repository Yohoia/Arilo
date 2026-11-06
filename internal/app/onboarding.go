package app

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
)

// onboarding is the window of the first launch, as Paste's: what Arilo
// is, its quick setup, and the permission to paste into other apps.
type onboarding struct {
	a    *arilo
	win  *mygo.Window
	step int // 0 introduction, 1 setup, 2 accessibility

	login   bool
	keep    float64
	rec     recorder
	trusted bool
	asked   bool // the user opened System Settings
}

const (
	onbIntro = iota
	onbSetup
	onbAccess
)

func (a *arilo) openOnboarding() {
	a.panel.hide()
	if a.win.onboarding != nil {
		showWindow(a.win.onboarding.win)
		return
	}
	o := &onboarding{a: a, login: mygo.App.OpenAtLogin(), keep: float64(a.core.set.Get().KeepHistory), trusted: macos.IsTrusted()}
	a.win.onboarding = o
	o.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "Arilo", Width: 544, Height: 680,
		TitleBarStyle: mygo.TitleBarHidden, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(o.view),
	})
	o.win.OnClose(func(e *mygo.CloseEvent) {
		// Closing it skips the rest: Arilo works with the defaults.
		if !a.quitting {
			o.finish(false)
		}
	})
	o.win.OnFocus(func() { o.trusted = macos.IsTrusted() })
	o.win.Center()
	showWindow(o.win)
}

// finish marks the onboarding done and, unless Arilo quits, shows the
// panel with what it holds.
func (o *onboarding) finish(show bool) {
	if err := o.a.core.set.Update(func(s *settings.Settings) { s.OnboardingDone = true }); err != nil {
		log.Print("settings: ", err)
	}
	a := o.a
	a.win.onboarding = nil
	o.win.Destroy()
	if show {
		a.panel.show()
	}
}

func (o *onboarding) view(c *ui.Context) {
	t := c.Theme()
	c.Root().Background(onbBackground(t))
	if c.Shortcut(ui.Super, ui.KeyW) {
		o.finish(false)
		return
	}
	ui.Column(c).Fill().Padding(0, 48, 40, 48).AlignItems(ui.Center).DragWindow().Children(func() {
		switch o.step {
		case onbIntro:
			o.intro(c)
		case onbSetup:
			o.setup(c)
		case onbAccess:
			o.access(c)
		}
	})
}

func onbBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#262526")
	}
	return ui.Hex("#E3E3E3")
}

func (o *onboarding) intro(c *ui.Context) {
	t := c.Theme()
	ui.Spacer(c)
	ui.Image(c, imgAppIconSmall).Size(176, 176)
	ui.Text(c, l10n.T("onboarding.mac-os.introduction.title")).FontSize(22).Bold().Margin(28, 0, 10, 0).TextAlign(ui.Center)
	ui.Text(c, l10n.T("onboarding.mac-os.introduction.subtitle")).FontSize(14).LineHeight(1.35).
		TextColor(t.Text.Alpha(0.85)).TextAlign(ui.Center).MaxWidth(420)
	ui.Box(c).Height(36)
	if bigButton(c, l10n.T("onboarding.introduction.primary-button-title")).Clicked() {
		o.step = onbSetup
	}
	ui.Spacer(c)
}

func (o *onboarding) setup(c *ui.Context) {
	t := c.Theme()
	sp := setPal(t)
	ui.Box(c).Height(64)
	ui.Image(c, imgAppIconSmall).Size(72, 72)
	ui.Text(c, l10n.T("onboarding.mac-os.setup.title")).FontSize(22).Bold().Margin(14, 0, 4, 0)
	ui.Text(c, l10n.T("onboarding.mac-os.setup.subtitle")).FontSize(14).TextColor(t.Text.Alpha(0.85))
	ui.Box(c).Height(28)
	ui.Column(c).FillWidth().Radius(12).Background(sp.group).Border(1, sp.line).Gap(1).Dividers(1, sp.line).Children(func() {
		onbRow(c, l10n.T("onboarding.mac-os.open-at-login.title"), l10n.T("onboarding.mac-os.open-at-login.subtitle"), func() {
			if ui.Switch(c.Key("login"), &o.login).Label(l10n.T("onboarding.mac-os.open-at-login.title")).Changed() {
				if err := mygo.App.SetOpenAtLogin(o.login); err != nil {
					o.login = !o.login
					go mygo.Dialog.Error(l10n.T("general.error"), err.Error())
				}
			}
		})
		onbRow(c, l10n.T("onboarding.mac-os.shortcut.title"), l10n.T("onboarding.mac-os.shortcut.subtitle"), func() {
			cur := o.a.core.set.Get().Shortcuts.Activate
			if v, changed := shortcutField(c.Key("activate"), &o.rec, cur); changed {
				o.setShortcut(v)
			}
		})
		onbRow(c, l10n.T("onboarding.mac-os.clipboard-history.title"), l10n.T("onboarding.mac-os.clipboard-history.subtitle"), func() {
			ui.Column(c).Width(150).Gap(2).AlignItems(ui.Center).Children(func() {
				if ui.StepSlider(c.Key("keep"), &o.keep, 0, 4, 1).FillWidth().Label(l10n.T("onboarding.mac-os.clipboard-history.title")).Changed() {
					r := settings.Retention(o.keep + 0.5)
					o.update(func(s *settings.Settings) { s.KeepHistory = r })
				}
				ui.Text(c, retentionLabel(settings.Retention(o.keep+0.5))).FontSize(12).TextColor(t.TextMuted)
			})
		})
	})
	if o.rec.err != "" {
		ui.Text(c, o.rec.err).FontSize(12).TextColor(t.Danger).Margin(8, 0, 0, 0)
	}
	ui.Spacer(c)
	if bigButton(c, l10n.T("general.action.continue")).Clicked() {
		if o.trusted {
			o.finish(true)
		} else {
			o.step = onbAccess
		}
	}
}

// onbRow is a row of the setup: a title, what it does, and its control.
func onbRow(c *ui.Context, title, detail string, control func()) {
	t := c.Theme()
	ui.Row(c).MinHeight(64).Padding(10, 16).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(14)
			ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted)
		})
		control()
	})
}

func retentionLabel(r settings.Retention) string {
	switch r {
	case settings.KeepDay:
		return "1 " + l10n.T("settings.general.history.day")
	case settings.KeepWeek:
		return "1 " + l10n.T("settings.general.history.week")
	case settings.KeepMonth:
		return "1 " + l10n.T("settings.general.history.month")
	case settings.KeepYear:
		return "1 " + l10n.T("settings.general.history.year")
	}
	return l10n.T("settings.general.history.forever")
}

func (o *onboarding) update(fn func(*settings.Settings)) {
	old := o.a.core.set.Get()
	cur := old
	fn(&cur)
	if err := o.a.core.set.Set(cur); err != nil {
		log.Print("settings: ", err)
	}
	o.a.applySettings(old, cur)
}

func (o *onboarding) setShortcut(v string) {
	o.update(func(s *settings.Settings) { s.Shortcuts.Activate = v })
	if v != "" && o.a.running && !mygo.GlobalShortcut.IsRegistered(v) {
		o.rec.err = l10n.T("shortcut-recorder.error.used-in-system")
	}
}

func (o *onboarding) access(c *ui.Context) {
	t := c.Theme()
	img := imgAXAccess
	if t.Dark {
		img = imgAXAccessDark
	}
	ui.Spacer(c)
	ui.Image(c, img).Size(400, 200).Radius(12)
	ui.Text(c, l10n.T("accessibility-access.enable-accessibility-access.title")).FontSize(22).Bold().Margin(28, 0, 10, 0)
	ui.Text(c, l10n.T("accessibility-access.enable-accessibility-access.subtitle")).FontSize(14).LineHeight(1.35).
		TextColor(t.Text.Alpha(0.85)).TextAlign(ui.Center).MaxWidth(420)
	ui.Box(c).Height(32)
	if o.trusted {
		ui.Text(c, l10n.T("settings.accessibility.granted")).FontSize(13).TextColor(t.Success)
		ui.Box(c).Height(16)
		if bigButton(c, l10n.T("general.get-started")).Clicked() {
			o.finish(true)
		}
	} else {
		if bigButton(c, l10n.T("accessibility-access.enable-accessibility-access.open-system-settings")).Clicked() {
			o.asked = true
			o.a.askAccessibility()
			o.watchTrust()
		}
		skip := ui.ButtonBase(c.Key("skip")).Margin(14, 0, 0, 0).Cursor(ui.CursorPointer).Label(l10n.T("accessibility-access.enable-accessibility-access.skip"))
		skip.Children(func() {
			ui.Text(c, l10n.T("accessibility-access.enable-accessibility-access.skip")).FontSize(13).TextColor(t.Accent)
		})
		if skip.Clicked() {
			o.finish(true)
		}
	}
	ui.Spacer(c)
}

// watchTrust notices the permission given in System Settings, for two
// minutes, and shows it.
func (o *onboarding) watchTrust() {
	win := o.win
	go func() {
		for range 120 {
			time.Sleep(time.Second)
			if macos.IsTrusted() {
				win.Update(func() { o.trusted = true })
				return
			}
		}
	}()
}

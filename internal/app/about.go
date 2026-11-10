package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
)

func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "0.1.0" // Unpackaged development and UI tests.
}

func (a *arilo) openAbout() {
	a.panel.hide()
	if a.win.about == nil {
		a.win.about = mygo.NewWindow(mygo.WindowOptions{
			Title: l10n.T("general.about"), Width: 320, Height: 368,
			TitleBarStyle: mygo.TitleBarHidden, DisableResize: true, DisableMinimize: true, DisableMaximize: true,
			Content: ui.View(a.aboutView),
		})
		a.win.about.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting {
				e.PreventDefault()
				a.win.about.Hide()
			}
		})
	}
	a.win.about.Center()
	showWindow(a.win.about)
}

func (a *arilo) aboutView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(36, 24, 24, 24).AlignItems(ui.Center).Gap(6).DragWindow().Children(func() {
		ui.Image(c, imgAppIconSmall).Size(128, 128)
		ui.Text(c, "Arilo").FontSize(22).Bold().Margin(6, 0, 0, 0)
		ui.Text(c, l10n.F("general.version-format", appVersion())).FontSize(12).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Text(c, "一个用 Go 编写的 macOS 剪贴板管理器，使用 MyGo 构建。").FontSize(11).TextColor(t.TextMuted).TextAlign(ui.Center)
	})
}

package app

import (
	"log"
	"time"

	"github.com/egoist/mygo"

	"arilo/internal/l10n"
)

func (a *arilo) setUpTray() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "arilo", Icon: statusFrames[0], IconIsTemplate: true, ToolTip: "Arilo"})
	if err != nil {
		log.Print("tray: ", err)
		return
	}
	a.tray.OnClick(a.panel.toggle)
	a.tray.OnRightClick(func() {
		a.panel.hide()
		a.tray.SetMenu(a.trayMenu())
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
	a.updateTray()
}

func (a *arilo) trayMenu() *mygo.Menu {
	paused, until := a.core.paused()
	pause := []*mygo.MenuItem{}
	if paused {
		pause = append(pause, &mygo.MenuItem{Label: l10n.T("general.action.resume"), Click: func(*mygo.MenuItem, *mygo.Window) { a.resume() }}, mygo.Separator())
	}
	for _, d := range pauseDurations {
		pause = append(pause, &mygo.MenuItem{Label: l10n.F("general.action.pause-for", durationLabel(d)),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.pause(d) }})
	}
	pause = append(pause, &mygo.MenuItem{Label: l10n.T("pause.until-resumed"), Click: func(*mygo.MenuItem, *mygo.Window) { a.pause(0) }})
	pauseLabel := l10n.T("general.action.pause-paste")
	if paused {
		pauseLabel = pausedLabel(until)
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: l10n.T("settings.shortcuts.activate-paste"), Accelerator: a.shortcut, Click: func(*mygo.MenuItem, *mygo.Window) { a.panel.show() }},
		{Label: l10n.T("settings.shortcuts.activate-paste-stack"), Accelerator: a.stackKey, Click: func(*mygo.MenuItem, *mygo.Window) { a.openStack() }},
		{Label: l10n.T("general.new-text-item"), Click: func(*mygo.MenuItem, *mygo.Window) { a.newTextItem() }},
		mygo.Separator(),
		{Label: pauseLabel, Submenu: pause},
		mygo.Separator(),
		{Label: l10n.T("general.settings") + "…", Accelerator: "Cmd+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }},
		{Label: l10n.T("general.about-paste"), Click: func(*mygo.MenuItem, *mygo.Window) { a.openAbout() }},
		mygo.Separator(),
		{Label: l10n.T("general.quit-paste"), Accelerator: "Cmd+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
}

// updateTray shows the paused icon while recording is paused, and the
// menu bar icon only when the settings show it.
func (a *arilo) updateTray() {
	if a.tray == nil || a.animating.Load() {
		return
	}
	icon := statusFrames[0]
	if p, _ := a.core.paused(); p {
		icon = statusPaused
	}
	_ = a.tray.SetIcon(icon, true)
}

// animateTray flips the menu bar icon, as Paste's does on every copy.
func (a *arilo) animateTray() {
	if a.tray == nil || !a.animating.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer func() {
			a.animating.Store(false)
			mygo.RunOnMain(a.updateTray)
		}()
		for i := 1; i < len(statusFrames); i++ {
			_ = a.tray.SetIcon(statusFrames[i], true)
			time.Sleep(28 * time.Millisecond)
		}
	}()
}

// Package app is Arilo: its core, which records copies and pastes them
// back, and its windows of native UI, the panel along the bottom of the
// screen, the Stack, the preview, the editor, Settings and the onboarding.
package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// arilo is the app: its core, its windows and the menu bar icon. Its
// fields are read and changed on the main thread.
type arilo struct {
	core  *core
	panel *panel
	tray  *mygo.Tray
	win   windows

	selfColor string // header color of items made in Arilo

	stack     *stack
	osd       *osd
	running   bool // ready ran: the system's shortcuts, tray and windows exist
	quitting  bool
	keepPanel bool // a menu or window of the panel's has the keyboard
	animating atomic.Bool
	shortcut  string // the registered activation shortcut
	stackKey  string // the registered Stack shortcut
}

// windows are Arilo's windows besides the panel, made when first opened.
type windows struct {
	about    *mygo.Window
	settings *settingsWin
	preview  *preview
	editors  map[int64]*editor // by item ID; new items by a negative key

	onboarding *onboarding
}

var nowFunc = time.Now

// imgAppIconSmall is Arilo's icon at the size cards and tips show it.
var imgAppIconSmall = func() *ui.Bitmap {
	bm, err := ui.DecodeBitmap(capture.Thumbnail(asset("img/AppIcon.png"), 256, 256))
	if err != nil {
		panic(err)
	}
	return bm
}()

func (a *arilo) ready() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	set := settings.Load(filepath.Join(dir, "settings.json"))
	st, err := store.Open(context.Background(), filepath.Join(dir, "arilo.db"))
	if err != nil {
		mygo.Dialog.Error("Arilo", err.Error())
		mygo.App.Quit()
		return
	}
	mygo.App.OnQuit(func() { st.Close() })

	a.selfColor = capture.IconColor(capture.Thumbnail(asset("img/AppIcon.png"), 128, 128))
	a.core = newCore(st, set)
	a.core.sound = playSound
	a.panel = newPanel(a)
	a.core.onChange = func() {
		if a.panel.win.IsVisible() {
			a.panel.reload()
		}
		a.updateTray()
	}
	a.core.onCopied = a.animateTray
	a.core.onRecorded = func(id int64) {
		if a.stack != nil {
			a.stack.recorded(id)
		}
	}

	a.running = true
	if set.Get().ShowInMenuBar {
		a.setUpTray()
	}
	a.registerShortcuts()
	a.core.start()

	if !set.Get().OnboardingDone {
		a.openOnboarding()
	} else if !mygo.App.WasOpenedAtLogin() {
		a.panel.show()
	}
}

// registerShortcuts binds the global shortcuts of the settings.
func (a *arilo) registerShortcuts() {
	if a.shortcut != "" {
		mygo.GlobalShortcut.Unregister(a.shortcut)
		a.shortcut = ""
	}
	if a.stackKey != "" {
		mygo.GlobalShortcut.Unregister(a.stackKey)
		a.stackKey = ""
	}
	sc := a.core.set.Get().Shortcuts
	if sc.Activate != "" {
		if err := mygo.GlobalShortcut.Register(sc.Activate, a.panel.toggle); err != nil {
			log.Printf("shortcut %s: %v", sc.Activate, err)
		} else {
			a.shortcut = sc.Activate
		}
	}
	if sc.PasteStack != "" && sc.PasteStack != sc.Activate {
		if err := mygo.GlobalShortcut.Register(sc.PasteStack, a.toggleStack); err != nil {
			log.Printf("shortcut %s: %v", sc.PasteStack, err)
		} else {
			a.stackKey = sc.PasteStack
		}
	}
}

// applySettings carries out a change of settings.
func (a *arilo) applySettings(old, cur settings.Settings) {
	if !a.running {
		return // a test of the window: nothing of the system to change
	}
	if old.Shortcuts.Activate != cur.Shortcuts.Activate || old.Shortcuts.PasteStack != cur.Shortcuts.PasteStack {
		a.registerShortcuts()
	}
	if old.ShowInMenuBar != cur.ShowInMenuBar {
		if cur.ShowInMenuBar && a.tray == nil {
			a.setUpTray()
		} else if !cur.ShowInMenuBar && a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
	}
	if old.KeepHistory != cur.KeepHistory {
		go a.core.prune()
	}
	if a.panel.win.IsVisible() {
		a.panel.win.SetContentProtection(!cur.ShowDuringScreenSharing)
	}
}

// showWindow brings one of Arilo's windows to the front: an accessory app
// has to activate itself for its windows to take the keyboard.
func showWindow(w *mygo.Window) {
	w.Show()
	mygo.App.Focus()
}

func (a *arilo) pause(d time.Duration) {
	a.core.pause(d)
	a.flashPaused()
}

func (a *arilo) resume() {
	a.core.resume()
	a.flashResumed()
}

func (a *arilo) togglePause() {
	if p, _ := a.core.paused(); p {
		a.resume()
	} else {
		a.pause(0)
	}
}

// pauseDurations are the times the Pause menu offers.
var pauseDurations = []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 8 * time.Hour}

func durationLabel(d time.Duration) string {
	if d < time.Hour {
		return l10n.F("pause.minutes", int(d/time.Minute))
	}
	return l10n.F("pause.hours", int(d/time.Hour))
}

// pausedLabel says how long recording stays paused.
func pausedLabel(until time.Time) string {
	if until.IsZero() {
		return l10n.T("general.paused")
	}
	return l10n.F("general.paused-until", until.Format("15:04"))
}

// askAccessibility asks the user to let Arilo paste into other apps:
// macOS's prompt, and System Settings at the list to turn it on in.
func (a *arilo) askAccessibility() {
	go func() {
		if !macos.AskTrust() {
			_ = mygo.Shell.OpenExternal(macos.AccessibilitySettingsURL)
			// Notice the permission when the user comes back.
			for range 120 {
				time.Sleep(time.Second)
				if macos.IsTrusted() {
					break
				}
			}
		}
		a.panel.win.Update(func() {
			a.panel.refreshTips()
			if a.stack != nil {
				a.stack.refreshAccess()
			}
		})
	}()
}

// Main runs Arilo until it quits.
func Main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return // the running Arilo shows its panel (OnSecondInstance)
	}
	a := &arilo{}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {}) // live in the menu bar
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	// Finder reopens the running bundle without starting a second process.
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.running && !a.quitting && a.panel != nil {
			a.panel.show()
		}
	})
	// Opening Arilo again shows its panel, or with --settings its Settings.
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if a.panel == nil {
			return
		}
		switch {
		case slices.Contains(args, "--settings"):
			a.openSettings()
		case slices.Contains(args, "--onboarding"):
			a.openOnboarding()
		case slices.Contains(args, "--stack"):
			a.toggleStack()
		default:
			a.panel.show()
		}
	})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// askToPasteDirectly tells, once a paste could only copy, that pasting
// into an app needs Accessibility, as Paste asks: the item is on the
// clipboard already, for the user to paste by hand. It blocks: call it
// off the main thread.
func (a *arilo) askToPasteDirectly(app string) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageInfo,
		Message:       l10n.F("paste-prompt.title", app),
		Detail:        l10n.T("paste-prompt.text"),
		Buttons:       []string{l10n.T("paste-prompt.enable"), l10n.T("paste-prompt.copy")},
		DefaultButton: 0, CancelButton: 1,
		CheckboxLabel: l10n.T("general.do-not-ask-again"),
	})
	if err != nil {
		return
	}
	if res.CheckboxChecked {
		_ = a.core.set.Update(func(s *settings.Settings) { s.NoPastePrompt = true })
	}
	if res.Button == 0 {
		mygo.RunOnMain(a.askAccessibility)
	} else {
		mygo.RunOnMain(a.flashCopied)
	}
}

//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

const (
	eventMaskKeyDown = 1 << 10 // NSEventMaskKeyDown
	eventTypeKeyDown = 10
	modCommand       = 1 << 20 // NSEventModifierFlagCommand
)

var cmdMonitor id

// ForwardCommandKeys sends the keys pressed with ⌘ to the first responder
// of a nonactivating panel while it is the key window. AppKit takes them
// for key equivalents, which go to the menus of the active app, and the
// panel's app is not active: without this, ⌘1…9, ⌘E and the others would
// reach nothing. Call it once, on the main thread.
func ForwardCommandKeys(nsWindow uintptr) {
	defer enter()()
	if cmdMonitor != 0 {
		return
	}
	win := id(nsWindow)
	block := objc.NewBlock(func(_ objc.Block, ev id) id {
		if ev == 0 || sendUint(ev, "type") != eventTypeKeyDown || sendUint(ev, "modifierFlags")&modCommand == 0 {
			return ev
		}
		if !sendBool(win, "isKeyWindow") {
			return ev
		}
		if r := send(win, "firstResponder"); r != 0 && r != win && sendBool(r, "respondsToSelector:", sel("keyDown:")) {
			send(r, "keyDown:", ev)
			return 0 // taken: AppKit does not look for a key equivalent
		}
		return ev
	})
	cmdMonitor = send(class("NSEvent"), "addLocalMonitorForEventsMatchingMask:handler:", uint64(eventMaskKeyDown), block)
	send(cmdMonitor, "retain")
}

const (
	modShift   = 1 << 17 // NSEventModifierFlagShift
	modControl = 1 << 18 // NSEventModifierFlagControl
)

var pasteBlock objc.Block // kept: AppKit calls it for as long as it watches

// WatchPaste calls fn, on the main thread, each time the user presses ⌘V
// in another app, as Arilo Stack needs to put the next item on the
// clipboard. It needs Accessibility (IsTrusted) to see other apps' keys.
// The function it returns stops watching.
func WatchPaste(fn func()) (stop func()) {
	defer enter()()
	pasteBlock = objc.NewBlock(func(_ objc.Block, ev id) {
		if ev == 0 || sendUint(ev, "type") != eventTypeKeyDown {
			return
		}
		flags := sendUint(ev, "modifierFlags")
		if flags&modCommand == 0 || flags&(modShift|modControl) != 0 || sendBool(ev, "isARepeat") {
			return
		}
		ch := goString(send(ev, "charactersIgnoringModifiers"))
		if ch == "v" || ch == "V" || sendUint(ev, "keyCode") == keyV {
			fn()
		}
	})
	m := send(class("NSEvent"), "addGlobalMonitorForEventsMatchingMask:handler:", uint64(eventMaskKeyDown), pasteBlock)
	send(m, "retain")
	return func() {
		defer enter()()
		send(class("NSEvent"), "removeMonitor:", m)
		send(m, "release")
	}
}

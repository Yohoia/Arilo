//go:build darwin

package macos

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Window levels (CGWindowLevel.h): the Dock's is 20; the status level is
// above it and below the menus of the menu bar and of context menus.
const statusWindowLevel = 25

// A borderless nonactivating panel: AppKit keeps a titled window clear of
// the Dock and rounds its corners, which a strip along the screen's edge
// must not be.
const styleNonactivatingPanel = 1 << 7

// PlaceAlongBottom moves an NSWindow to the bottom edge of the screen the
// pointer is on, as wide as the screen and height points tall, over the
// Dock, as Paste's panel lies. Call it on the main thread, after the
// window shows: showing a window moves it where AppKit wants it.
func PlaceAlongBottom(nsWindow uintptr, height float64) {
	defer enter()()
	win := id(nsWindow)
	mouse := msgPoint(class("NSEvent"), uintptr(sel("mouseLocation")))
	screens := send(class("NSScreen"), "screens")
	scr := send(class("NSScreen"), "mainScreen")
	for i := uint(0); i < sendUint(screens, "count"); i++ {
		s := send(screens, "objectAtIndex:", i)
		f := msgRect(s, uintptr(sel("frame")))
		if mouse.X >= f.Origin.X && mouse.X < f.Origin.X+f.Size.W && mouse.Y >= f.Origin.Y && mouse.Y < f.Origin.Y+f.Size.H {
			scr = s
			break
		}
	}
	f := msgRect(scr, uintptr(sel("frame")))
	f.Size.H = height
	if sendUint(win, "styleMask") != styleNonactivatingPanel {
		send(win, "setStyleMask:", uint(styleNonactivatingPanel))
	}
	// Changing the style leaves the window itself first responder: give
	// the keyboard back to the view that draws the content.
	if v := responderView(send(win, "contentView")); v != 0 && send(win, "firstResponder") != v {
		sendBool(win, "makeFirstResponder:", v)
	}
	send(win, "setLevel:", statusWindowLevel)
	msgSetFrame(win, uintptr(sel("setFrame:display:")), f, true)
}

// responderView finds the view of a window's content that takes the
// keyboard: MyGo's surface, the content view or one inside it.
func responderView(v id) id {
	if v == 0 {
		return 0
	}
	if sendBool(v, "acceptsFirstResponder") {
		return v
	}
	subs := send(v, "subviews")
	for i := uint(0); i < sendUint(subs, "count"); i++ {
		if r := responderView(send(subs, "objectAtIndex:", i)); r != 0 {
			return r
		}
	}
	return 0
}

var (
	objectGetClass func(obj id) uintptr
	objectSetClass func(obj id, cls uintptr) uintptr
	nonKeyClasses  = map[uintptr]uintptr{} // by the class they derive from
)

// Collection behavior: on every Space, over full-screen apps.
const (
	canJoinAllSpaces    = 1 << 0
	fullScreenAuxiliary = 1 << 8
	floatingWindowLevel = 3
)

// MakeFloatingPalette turns a window into a palette that floats over the
// windows of every app and every Space, and never takes the keyboard, as
// Paste's Stack: the user keeps typing, and pasting, in their app while it
// shows; its buttons still take clicks. Call it on the main thread.
func MakeFloatingPalette(nsWindow uintptr) {
	defer enter()()
	win := id(nsWindow)
	if objectGetClass == nil {
		lib := mustOpen("/usr/lib/libobjc.A.dylib")
		purego.RegisterLibFunc(&objectGetClass, lib, "object_getClass")
		purego.RegisterLibFunc(&objectSetClass, lib, "object_setClass")
	}
	base := objectGetClass(win)
	cls, ok := nonKeyClasses[base]
	if !ok {
		c, err := objc.RegisterClass("AriloPalette"+itoa(len(nonKeyClasses)), objc.Class(base), nil, nil, []objc.MethodDef{
			{Cmd: sel("canBecomeKeyWindow"), Fn: func(id, objc.SEL) bool { return false }},
			{Cmd: sel("canBecomeMainWindow"), Fn: func(id, objc.SEL) bool { return false }},
		})
		if err != nil {
			return
		}
		cls = uintptr(c)
		nonKeyClasses[base] = cls
	}
	objectSetClass(win, cls)
	send(win, "setHidesOnDeactivate:", false)
	send(win, "setLevel:", floatingWindowLevel)
	send(win, "setCollectionBehavior:", uint(canJoinAllSpaces|fullScreenAuxiliary))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

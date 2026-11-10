//go:build darwin

package macos

import (
	"strings"
	"sync/atomic"
	"time"
)

// App describes a running application.
type App struct {
	BundleID string
	Name     string
	Path     string // the .app bundle
	PID      int
}

// FrontmostApp returns the application that has the keyboard: the source
// of a copy, or the target of a paste. ok is false when there is none.
func FrontmostApp() (App, bool) {
	defer enter()()
	ws := send(class("NSWorkspace"), "sharedWorkspace")
	a := send(ws, "frontmostApplication")
	if a == 0 {
		return App{}, false
	}
	return runningApp(a), true
}

func runningApp(a id) App {
	var path string
	if u := send(a, "bundleURL"); u != 0 {
		path = goString(send(u, "path"))
	}
	return App{
		BundleID: goString(send(a, "bundleIdentifier")),
		Name:     goString(send(a, "localizedName")),
		Path:     path,
		PID:      sendInt(a, "processIdentifier"),
	}
}

// AppPath returns where the app of a bundle identifier is installed, or "".
func AppPath(bundleID string) string {
	if bundleID == "" {
		return ""
	}
	defer enter()()
	ws := send(class("NSWorkspace"), "sharedWorkspace")
	u := send(ws, "URLForApplicationWithBundleIdentifier:", nsString(bundleID))
	if u == 0 {
		return ""
	}
	return goString(send(u, "path"))
}

// Activate brings the running app of pid to the front, as the target of a
// paste after one of Arilo's own windows had the keyboard.
func Activate(pid int) bool {
	defer enter()()
	a := send(class("NSRunningApplication"), "runningApplicationWithProcessIdentifier:", int32(pid))
	if a == 0 {
		return false
	}
	return sendBool(a, "activateWithOptions:", uint(0))
}

// SelfPID is this process's identifier, to tell Arilo's own windows from
// the app a copy came from.
func SelfPID() int {
	defer enter()()
	return sendInt(send(class("NSProcessInfo"), "processInfo"), "processIdentifier")
}

var (
	axIsProcessTrusted            func() bool
	axIsProcessTrustedWithOptions func(options uintptr) bool

	cgEventSourceCreate        func(state int32) uintptr
	cgEventCreateKeyboardEvent func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags            func(event uintptr, flags uint64)
	cgEventPost                func(tap uint32, event uintptr)
)

// IsTrusted reports whether the user lets Arilo control the computer
// (Accessibility), which synthesizing ⌘V into another app needs.
func IsTrusted() bool {
	load()
	return axIsProcessTrusted()
}

// AskTrust shows macOS's prompt to let Arilo control the computer, which
// offers to open System Settings, and reports whether it already may.
func AskTrust() bool {
	defer enter()()
	opts := send(class("NSDictionary"), "dictionaryWithObject:forKey:",
		send(class("NSNumber"), "numberWithBool:", true), nsString("AXTrustedCheckOptionPrompt"))
	return axIsProcessTrustedWithOptions(uintptr(opts))
}

// AccessibilitySettingsURL opens Privacy & Security › Accessibility.
const AccessibilitySettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"

const (
	keyV           = 9       // kVK_ANSI_V
	flagCommand    = 1 << 20 // kCGEventFlagMaskCommand
	hidSystemState = 1       // kCGEventSourceStateHIDSystemState
	hidEventTap    = 0       // kCGHIDEventTap
)

var lastPress atomic.Int64 // Unix ms of the last synthesized ⌘V

// PressedRecently reports a ⌘V that PressPaste made in the last d, which
// watchers of the keyboard see as the user's.
func PressedRecently(d time.Duration) bool {
	return time.Since(time.UnixMilli(lastPress.Load())) < d
}

// PressPaste synthesizes ⌘V for the app that has the keyboard. It needs
// Accessibility (IsTrusted); without it macOS drops the events silently.
func PressPaste() {
	load()
	src := cgEventSourceCreate(hidSystemState)
	if src != 0 {
		defer cfRelease(src)
	}
	down := cgEventCreateKeyboardEvent(src, keyV, true)
	up := cgEventCreateKeyboardEvent(src, keyV, false)
	if down == 0 || up == 0 {
		return
	}
	defer cfRelease(down)
	defer cfRelease(up)
	cgEventSetFlags(down, flagCommand)
	cgEventSetFlags(up, flagCommand)
	lastPress.Store(time.Now().UnixMilli())
	cgEventPost(hidEventTap, down)
	time.Sleep(8 * time.Millisecond)
	cgEventPost(hidEventTap, up)
}

// BundleInfo returns the identifier and the name Finder shows of the app
// bundle at path.
func BundleInfo(path string) (bundleID, name string, ok bool) {
	defer enter()()
	b := send(class("NSBundle"), "bundleWithPath:", nsString(path))
	if b == 0 {
		return "", "", false
	}
	bundleID = goString(send(b, "bundleIdentifier"))
	name = goString(send(send(class("NSFileManager"), "defaultManager"), "displayNameAtPath:", nsString(path)))
	name = strings.TrimSuffix(name, ".app")
	return bundleID, name, bundleID != ""
}

// Opener is an app that opens a file or a URL.
type Opener struct {
	Name, Path string
}

// nsURL makes an NSURL of a path (file:) or a URL.
func nsURL(target string, file bool) id {
	if file {
		return send(class("NSURL"), "fileURLWithPath:", nsString(target))
	}
	return send(class("NSURL"), "URLWithString:", nsString(target))
}

// OpenersOf lists the apps that open a file (file is true) or a URL, the
// default one first, as Finder's "Open With" does. It needs macOS 12.
func OpenersOf(target string, file bool) []Opener {
	defer enter()()
	u := nsURL(target, file)
	if u == 0 {
		return nil
	}
	ws := send(class("NSWorkspace"), "sharedWorkspace")
	if !sendBool(ws, "respondsToSelector:", sel("URLsForApplicationsToOpenURL:")) {
		return nil
	}
	def := ""
	if d := send(ws, "URLForApplicationToOpenURL:", u); d != 0 {
		def = goString(send(d, "path"))
	}
	apps := send(ws, "URLsForApplicationsToOpenURL:", u)
	fm := send(class("NSFileManager"), "defaultManager")
	var out []Opener
	seen := map[string]bool{}
	for i := uint(0); apps != 0 && i < sendUint(apps, "count"); i++ {
		p := goString(send(send(apps, "objectAtIndex:", i), "path"))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		name := strings.TrimSuffix(goString(send(fm, "displayNameAtPath:", nsString(p))), ".app")
		o := Opener{Name: name, Path: p}
		if p == def {
			out = append([]Opener{o}, out...)
		} else {
			out = append(out, o)
		}
	}
	return out
}

// OpenWith opens a file or a URL in the app at appPath.
func OpenWith(target string, file bool, appPath string) bool {
	defer enter()()
	u := nsURL(target, file)
	if u == 0 || appPath == "" {
		return false
	}
	ws := send(class("NSWorkspace"), "sharedWorkspace")
	cfg := send(class("NSWorkspaceOpenConfiguration"), "configuration")
	send(ws, "openURLs:withApplicationAtURL:configuration:completionHandler:",
		nsArray(u), send(class("NSURL"), "fileURLWithPath:", nsString(appPath)), cfg, uintptr(0))
	return true
}

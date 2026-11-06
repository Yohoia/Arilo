//go:build darwin

// Package macos drives the few macOS APIs that MyGo does not wrap and Arilo
// needs: the general pasteboard with every representation of every item,
// the frontmost application, synthesized key presses, the Accessibility
// trust check and Vision's text recognition. It calls Objective-C and C
// through purego, as MyGo does, without cgo.
//
// Every exported function is safe to call from any goroutine: each pins its
// OS thread for the duration of the call and drains its own autorelease
// pool.
package macos

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type id = objc.ID

// point and rect mirror CGPoint and CGRect.
type point struct{ X, Y float64 }
type rect struct {
	Origin point
	Size   struct{ W, H float64 }
}

var (
	loadOnce sync.Once

	poolPush func() uintptr
	poolPop  func(uintptr)

	cfRelease func(uintptr)

	// objc_msgSend typed for arguments and results of floats and structs,
	// which objc.Send does not pass.
	msgFloat    func(obj id, s uintptr) float64
	msgRect     func(obj id, s uintptr) rect
	msgSetFrame func(obj id, s uintptr, r rect, display bool)
	msgPoint    func(cls id, s uintptr) point

	selCache sync.Map // string → objc.SEL
)

func load() {
	loadOnce.Do(func() {
		libObjC := mustOpen("/usr/lib/libobjc.A.dylib")
		mustOpen("/System/Library/Frameworks/Foundation.framework/Foundation")
		mustOpen("/System/Library/Frameworks/AppKit.framework/AppKit")
		libCF := mustOpen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		libCG := mustOpen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		libAX := mustOpen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices")
		// Vision is loaded lazily by OCR: most launches never need it.

		purego.RegisterLibFunc(&poolPush, libObjC, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&poolPop, libObjC, "objc_autoreleasePoolPop")
		purego.RegisterLibFunc(&cfRelease, libCF, "CFRelease")

		msgSend, err := purego.Dlsym(libObjC, "objc_msgSend")
		if err != nil {
			panic(err)
		}
		purego.RegisterFunc(&msgFloat, msgSend)
		purego.RegisterFunc(&msgRect, msgSend)
		purego.RegisterFunc(&msgSetFrame, msgSend)
		purego.RegisterFunc(&msgPoint, msgSend)

		purego.RegisterLibFunc(&cgEventSourceCreate, libCG, "CGEventSourceCreate")
		purego.RegisterLibFunc(&cgEventCreateKeyboardEvent, libCG, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlags, libCG, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventPost, libCG, "CGEventPost")

		purego.RegisterLibFunc(&axIsProcessTrusted, libAX, "AXIsProcessTrusted")
		purego.RegisterLibFunc(&axIsProcessTrustedWithOptions, libAX, "AXIsProcessTrustedWithOptions")
	})
}

func mustOpen(path string) uintptr {
	h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic("arilo/macos: cannot load " + path + ": " + err.Error())
	}
	return h
}

// enter pins the goroutine to its thread and opens an autorelease pool;
// the function it returns closes both. Use as `defer enter()()`.
func enter() func() {
	load()
	runtime.LockOSThread()
	p := poolPush()
	return func() {
		poolPop(p)
		runtime.UnlockOSThread()
	}
}

func sel(name string) objc.SEL {
	if s, ok := selCache.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selCache.Store(name, s)
	return s
}

func class(name string) id { return id(objc.GetClass(name)) }

// send sends a message returning an object (or nil).
func send(o id, selector string, args ...any) id {
	return objc.Send[id](o, sel(selector), args...)
}

func sendUint(o id, selector string, args ...any) uint {
	return objc.Send[uint](o, sel(selector), args...)
}

func sendInt(o id, selector string, args ...any) int {
	return objc.Send[int](o, sel(selector), args...)
}

func sendBool(o id, selector string, args ...any) bool {
	return objc.Send[bool](o, sel(selector), args...)
}

// nsString returns an autoreleased NSString holding s.
func nsString(s string) id {
	if s == "" {
		return send(class("NSString"), "string")
	}
	b := []byte(s)
	str := send(send(class("NSString"), "alloc"), "initWithBytes:length:encoding:",
		unsafe.Pointer(&b[0]), uint(len(b)), uint(4)) // NSUTF8StringEncoding
	runtime.KeepAlive(b)
	return send(str, "autorelease")
}

// goString copies an NSString into Go; nil is "".
func goString(s id) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](s, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// nsData returns an autoreleased NSData holding a copy of b.
func nsData(b []byte) id {
	if len(b) == 0 {
		return send(class("NSData"), "data")
	}
	d := send(class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), uint(len(b)))
	runtime.KeepAlive(b)
	return d
}

// goBytes copies an NSData into Go; nil is nil.
func goBytes(d id) []byte {
	if d == 0 {
		return nil
	}
	n := sendUint(d, "length")
	if n == 0 {
		return []byte{}
	}
	p := objc.Send[unsafe.Pointer](d, sel("bytes"))
	out := make([]byte, n)
	copy(out, unsafe.Slice((*byte)(p), n))
	return out
}

// goStrings copies an NSArray of NSString.
func goStrings(arr id) []string {
	if arr == 0 {
		return nil
	}
	n := sendUint(arr, "count")
	out := make([]string, 0, n)
	for i := uint(0); i < n; i++ {
		out = append(out, goString(send(arr, "objectAtIndex:", i)))
	}
	return out
}

func nsArray(objs ...id) id {
	arr := send(class("NSMutableArray"), "array")
	for _, o := range objs {
		send(arr, "addObject:", o)
	}
	return arr
}

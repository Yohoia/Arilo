//go:build darwin

package macos

import (
	"errors"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

var (
	visionOnce sync.Once
	visionErr  error
)

func loadVision() error {
	visionOnce.Do(func() {
		load()
		_, visionErr = purego.Dlopen("/System/Library/Frameworks/Vision.framework/Vision", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	})
	return visionErr
}

// ErrNoText is returned by RecognizeText for an image without text.
var ErrNoText = errors.New("macos: no text found in the image")

// RecognizeText runs Vision's accurate text recognition on an image (PNG,
// JPEG, TIFF, HEIC…) and returns its lines, top to bottom, joined by
// newlines. It takes from a few hundred milliseconds to seconds: call it
// off the main thread.
func RecognizeText(image []byte) (string, error) {
	if err := loadVision(); err != nil {
		return "", err
	}
	defer enter()()
	handler := send(send(class("VNImageRequestHandler"), "alloc"), "initWithData:options:",
		nsData(image), send(class("NSDictionary"), "dictionary"))
	if handler == 0 {
		return "", errors.New("macos: Vision cannot read the image")
	}
	handler = send(handler, "autorelease")
	req := send(send(send(class("VNRecognizeTextRequest"), "alloc"), "init"), "autorelease")
	send(req, "setRecognitionLevel:", int(0)) // VNRequestTextRecognitionLevelAccurate
	send(req, "setUsesLanguageCorrection:", true)
	send(req, "setRecognitionLanguages:", nsArray(nsString("zh-Hans"), nsString("zh-Hant"), nsString("en-US")))
	if sendBool(req, "respondsToSelector:", sel("setAutomaticallyDetectsLanguage:")) {
		send(req, "setAutomaticallyDetectsLanguage:", true)
	}
	if !sendBool(handler, "performRequests:error:", nsArray(req), uintptr(0)) {
		return "", errors.New("macos: text recognition failed")
	}
	results := send(req, "results")
	n := uint(0)
	if results != 0 {
		n = sendUint(results, "count")
	}
	lines := make([]string, 0, n)
	for i := uint(0); i < n; i++ {
		obs := send(results, "objectAtIndex:", i)
		cands := send(obs, "topCandidates:", uint(1))
		if cands == 0 || sendUint(cands, "count") == 0 {
			continue
		}
		if s := strings.TrimSpace(goString(send(send(cands, "firstObject"), "string"))); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return "", ErrNoText
	}
	return strings.Join(lines, "\n"), nil
}

// ImageToPNG converts image data AppKit can read (TIFF, PDF, HEIC, JPEG…)
// to PNG, and returns its size in pixels.
func ImageToPNG(data []byte) (png []byte, width, height int, ok bool) {
	defer enter()()
	rep := send(class("NSBitmapImageRep"), "imageRepWithData:", nsData(data))
	if rep == 0 {
		return nil, 0, 0, false
	}
	width, height = sendInt(rep, "pixelsWide"), sendInt(rep, "pixelsHigh")
	out := send(rep, "representationUsingType:properties:", uint(4), // NSBitmapImageFileTypePNG
		send(class("NSDictionary"), "dictionary"))
	if out == 0 {
		return nil, 0, 0, false
	}
	return goBytes(out), width, height, true
}

// ColorFromArchive decodes the NSColor that color pickers put on the
// pasteboard (com.apple.cocoa.pasteboard.color) as sRGB components 0–1.
func ColorFromArchive(data []byte) (r, g, b, a float64, ok bool) {
	defer enter()()
	c := send(class("NSKeyedUnarchiver"), "unarchivedObjectOfClass:fromData:error:",
		class("NSColor"), nsData(data), uintptr(0))
	if c == 0 {
		// Older pickers archive with NSArchiver.
		c = send(class("NSUnarchiver"), "unarchiveObjectWithData:", nsData(data))
	}
	if c == 0 || !sendBool(c, "isKindOfClass:", class("NSColor")) {
		return 0, 0, 0, 0, false
	}
	c = send(c, "colorUsingColorSpace:", send(class("NSColorSpace"), "sRGBColorSpace"))
	if c == 0 {
		return 0, 0, 0, 0, false
	}
	return msgFloat(c, uintptr(sel("redComponent"))), msgFloat(c, uintptr(sel("greenComponent"))),
		msgFloat(c, uintptr(sel("blueComponent"))), msgFloat(c, uintptr(sel("alphaComponent"))), true
}

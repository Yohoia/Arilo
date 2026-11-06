//go:build darwin

package macos

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// These tests touch the real general pasteboard: they save what it holds
// and put it back.

func TestPasteboardRoundTrip(t *testing.T) {
	saved, _ := Read()
	t.Cleanup(func() {
		if len(saved) > 0 {
			_, _ = Write(saved)
		}
	})

	before := ChangeCount()
	items := []Item{{Reps: []Rep{
		{Type: "public.utf8-plain-text", Data: []byte("Arilo 你好")},
		{Type: "public.html", Data: []byte("<b>Arilo 你好</b>")},
		{Type: "com.arilo.item-id", Data: []byte("42")},
	}}}
	count, err := Write(items)
	if err != nil {
		t.Fatal(err)
	}
	if count <= before {
		t.Fatalf("change count %d did not grow past %d", count, before)
	}
	got, readCount := Read()
	if readCount != count {
		t.Errorf("read at count %d, wrote at %d", readCount, count)
	}
	if len(got) != 1 {
		t.Fatalf("read %d items, want 1", len(got))
	}
	for _, r := range items[0].Reps {
		d, ok := got[0].Get(r.Type)
		if !ok || !bytes.Equal(d, r.Data) {
			t.Errorf("type %s: got %q (%v), want %q", r.Type, d, ok, r.Data)
		}
	}
	if !strings.Contains(strings.Join(Types(), ","), "com.arilo.item-id") {
		t.Errorf("types %v lack the custom type", Types())
	}
}

func TestFrontmostApp(t *testing.T) {
	a, ok := FrontmostApp()
	if !ok || a.PID == 0 {
		t.Fatalf("no frontmost app: %+v", a)
	}
	t.Logf("frontmost: %+v", a)
	if p := AppPath("com.apple.finder"); !strings.HasSuffix(p, "Finder.app") {
		t.Errorf("Finder at %q", p)
	}
	if SelfPID() != os.Getpid() {
		t.Errorf("SelfPID %d, os %d", SelfPID(), os.Getpid())
	}
	t.Logf("trusted: %v", IsTrusted())
	if id, name, ok := BundleInfo("/System/Library/CoreServices/Finder.app"); !ok || id != "com.apple.finder" || name == "" {
		t.Errorf("Finder bundle: %q %q %v", id, name, ok)
	}
}

func TestRecognizeText(t *testing.T) {
	img := os.Getenv("ARILO_OCR_IMAGE")
	if img == "" {
		t.Skip("set ARILO_OCR_IMAGE to an image with text")
	}
	data, err := os.ReadFile(img)
	if err != nil {
		t.Fatal(err)
	}
	text, err := RecognizeText(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recognized:\n%s", text)
	png, w, h, ok := ImageToPNG(data)
	if !ok || w == 0 || h == 0 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("ImageToPNG: %d×%d ok=%v", w, h, ok)
	}
}

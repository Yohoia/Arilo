//go:build darwin

package macos

import (
	"bytes"
	"os"
	"strings"
	"sync"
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

func TestPasteboardConcurrentAccess(t *testing.T) {
	saved, _ := Read()
	t.Cleanup(func() { _, _ = Write(saved) })
	start := make(chan struct{})
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for range 40 {
				if worker%2 == 0 {
					_, err := Write([]Item{{Reps: []Rep{{Type: "public.utf8-plain-text", Data: []byte("Arilo concurrent pasteboard test")}}}})
					if err != nil {
						t.Error(err)
					}
				} else {
					Read()
					Types()
					ChangeCount()
				}
			}
		}()
	}
	close(start)
	workers.Wait()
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
	if o := OpenersOf("https://example.com", false); len(o) == 0 || o[0].Path == "" {
		t.Errorf("no apps open https: %+v", o)
	} else {
		t.Logf("https opens in %s (of %d)", o[0].Name, len(o))
	}
	if o := OpenersOf("/System/Library/CoreServices/Finder.app/Contents/Info.plist", true); len(o) == 0 {
		t.Errorf("no apps open a plist")
	}
	if id, name, ok := BundleInfo("/System/Library/CoreServices/Finder.app"); !ok || id != "com.apple.finder" || name == "" {
		t.Errorf("Finder bundle: %q %q %v", id, name, ok)
	}
}

func TestRecognizeText(t *testing.T) {
	img := os.Getenv("ARILO_OCR_IMAGE")
	fixture := img == ""
	if img == "" {
		img = "testdata/ocr.png"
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
	if fixture && strings.Join(strings.Fields(text), " ") != "ARILO OCR 2026" {
		t.Errorf("recognized %q, want ARILO OCR 2026", text)
	}
	png, w, h, ok := ImageToPNG(data)
	if !ok || w == 0 || h == 0 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("ImageToPNG: %d×%d ok=%v", w, h, ok)
	}
}

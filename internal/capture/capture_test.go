package capture

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"arilo/internal/macos"
	"arilo/internal/store"
)

func item(reps ...macos.Rep) []macos.Item { return []macos.Item{{Reps: reps}} }
func text(s string) macos.Rep             { return macos.Rep{Type: TypeText, Data: []byte(s)} }

func pngOf(w, h int, c color.Color) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func TestClassify(t *testing.T) {
	var c Classifier
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	os.WriteFile(f, []byte("eighteen bytes!!!!"), 0o644)

	cases := []struct {
		name  string
		items []macos.Item
		kind  store.Kind
		keep  bool
	}{
		{"text", item(text("The quick brown fox jumps over the lazy dog")), store.KindText, true},
		{"link", item(text("  https://github.com/egoist/mygo \n")), store.KindLink, true},
		{"not a link", item(text("see https://x.com now")), store.KindText, true},
		{"hex color", item(text("#5586F4")), store.KindColor, true},
		{"rgb color", item(text("rgb(85, 134, 244)")), store.KindColor, true},
		{"number", item(text("123456")), store.KindText, true},
		{"blank", item(text(" \n ")), 0, false},
		{"image", item(macos.Rep{Type: TypePNG, Data: pngOf(512, 512, color.White)}), store.KindImage, true},
		{"file", item(macos.Rep{Type: TypeFileURL, Data: []byte("file://" + f)}), store.KindFile, true},
		{"unknown", item(macos.Rep{Type: "com.example.private", Data: []byte{1, 2}}), store.KindUnknown, true},
	}
	for _, tc := range cases {
		it, _, keep := c.Classify(tc.items)
		if keep != tc.keep || (keep && it.Kind != tc.kind) {
			t.Errorf("%s: kind %d keep %v, want %d %v", tc.name, it.Kind, keep, tc.kind, tc.keep)
		}
		if keep && it.Checksum == "" {
			t.Errorf("%s: no checksum", tc.name)
		}
	}

	it, _, _ := c.Classify(item(macos.Rep{Type: TypePNG, Data: pngOf(512, 512, color.White)}))
	if it.Meta.Width != 512 || it.Meta.Height != 512 || len(it.Preview) == 0 {
		t.Errorf("image meta %+v, preview %d bytes", it.Meta, len(it.Preview))
	}
	it, _, _ = c.Classify(item(macos.Rep{Type: TypeFileURL, Data: []byte("file://" + f)}))
	if it.Meta.Size != 18 || len(it.Meta.Paths) != 1 {
		t.Errorf("file meta %+v", it.Meta)
	}
	it, _, _ = c.Classify(item(text("#abc")))
	if it.Meta.Color != "#AABBCC" {
		t.Errorf("short hex: %q", it.Meta.Color)
	}
}

func TestTextMeta(t *testing.T) {
	m := TextMeta("The quick brown fox jumps over the lazy dog")
	if m.Chars != 43 || m.Words != 9 || m.Lines != 1 {
		t.Errorf("english: %+v, want 43 chars 9 words 1 line (as Paste counts)", m)
	}
	m = TextMeta("你好世界\nhello world\n")
	if m.Chars != 17 || m.Words != 6 || m.Lines != 2 {
		t.Errorf("mixed: %+v", m)
	}
}

func TestMarkers(t *testing.T) {
	secret := item(text("hunter2"), macos.Rep{Type: "org.nspasteboard.ConcealedType"})
	if !IsConcealed(secret) || IsTransient(secret) {
		t.Error("concealed content not told apart")
	}
	own := item(text("x"), macos.Rep{Type: TypeItemID, Data: []byte("42")})
	if id, ok := IsOwn(own); !ok || id != 42 {
		t.Errorf("own write: %d %v", id, ok)
	}
}

func TestIconColor(t *testing.T) {
	if got := IconColor(pngOf(64, 64, color.NRGBA{R: 0xE9, G: 0x8D, B: 0x2F, A: 255})); got != "#E98D2F" {
		t.Errorf("orange icon: %s", got)
	}
	if got := IconColor(pngOf(64, 64, color.NRGBA{R: 200, G: 200, B: 200, A: 255})); got != "#C8C8C8" {
		t.Errorf("gray icon: %s", got)
	}
	if !IsLight("#EDB232") || IsLight("#152548") {
		t.Error("IsLight")
	}
}

func TestParseHead(t *testing.T) {
	page := `<html><head><title> GitHub - egoist/mygo </title>
	<meta property="og:title" content="egoist/mygo">
	<meta name="description" content="Desktop apps in Go">
	<meta property="og:image" content="/img.png"></head><body><meta name="x" content="y">`
	m := parseHead(strings.NewReader(page))
	if m["og:title"] != "egoist/mygo" || m["title"] != "GitHub - egoist/mygo" || m["description"] != "Desktop apps in Go" || m["x"] != "" {
		t.Errorf("head %v", m)
	}
}

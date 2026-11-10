package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/macos"
	"arilo/internal/store"
)

func TestDragSelectionContent(t *testing.T) {
	p := testPanel(t)
	ctx := context.Background()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	makeItem := func(kind store.Kind, text string, reps ...macos.Rep) store.Item {
		t.Helper()
		it := store.Item{Kind: kind, Text: text, Copied: time.Now(), Checksum: text}
		id, err := p.a.core.st.Insert(ctx, it, store.Data{Items: []macos.Item{{Reps: reps}}})
		if err != nil {
			t.Fatal(err)
		}
		it.ID = id
		return it
	}
	text := makeItem(store.KindText, "hello", macos.Rep{Type: capture.TypeText, Data: []byte("hello")}, macos.Rep{Type: capture.TypeHTML, Data: []byte("<b>hello</b>")})
	second := makeItem(store.KindText, "world", macos.Rep{Type: capture.TypeText, Data: []byte("world")})
	img := makeItem(store.KindImage, "image", macos.Rep{Type: capture.TypePNG, Data: pngData.Bytes()})
	otherImage := makeItem(store.KindImage, "other image", macos.Rep{Type: capture.TypePNG, Data: pngData.Bytes()})
	file := store.Item{ID: 99, Kind: store.KindFile, Meta: store.Meta{Paths: []string{filepath.Join(t.TempDir(), "one.txt"), filepath.Join(t.TempDir(), "two.txt")}}}

	t.Run("texts stay joined", func(t *testing.T) {
		p.items = []store.Item{text, second}
		p.pickAll()
		got := p.dragData(text)
		b, err := got.Read(transfer.Text)
		if err != nil || string(b) != "hello\nworld" {
			t.Fatalf("text %q: %v", b, err)
		}
	})
	t.Run("multiple images", func(t *testing.T) {
		p.items = []store.Item{img, otherImage}
		p.pickAll()
		got := p.dragData(img).Items()
		if len(got) != 2 {
			t.Fatalf("got %d transfer items, want both images", len(got))
		}
		for _, item := range got {
			b, err := item.Read(transfer.PNG)
			if err != nil || !bytes.Equal(b, pngData.Bytes()) {
				t.Fatalf("image lost: %v", err)
			}
		}
	})
	t.Run("mixed selection retains formats and order", func(t *testing.T) {
		p.items = []store.Item{text, file, img}
		p.pickAll()
		got := p.dragData(file)
		items := got.Items()
		if len(items) != 4 {
			t.Fatalf("got %d transfer items, want text, two files and image", len(items))
		}
		b, err := items[0].Read(transfer.HTML)
		if err != nil || string(b) != "<b>hello</b>" {
			t.Fatalf("rich text lost: %q %v", b, err)
		}
		paths, err := got.Files()
		if err != nil || !slices.Equal(paths, file.Meta.Paths) {
			t.Fatalf("files %v: %v", paths, err)
		}
		b, err = items[3].Read(transfer.PNG)
		if err != nil || !bytes.Equal(b, pngData.Bytes()) {
			t.Fatalf("image lost: %v", err)
		}
	})
}

func TestDragToPinboard(t *testing.T) {
	ctx := context.Background()
	p := testPanel(t)
	st := p.a.core.st
	now := time.Now()
	var ids []int64
	for i, s := range []string{"one", "two", "three"} {
		id, err := st.Insert(ctx, store.Item{Kind: store.KindText, Text: s, Meta: capture.TextMeta(s), Checksum: s, Copied: now.Add(time.Duration(i) * time.Second)},
			store.Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte(s)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	pb, _ := st.CreatePinboard(ctx, "工作", 4)
	p.noNativeDrag = true
	loadPanel(t, p)

	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			p.toolbar(c)
			p.strip(c)
		})
	}
	tt := ui.NewTester(view, 1400, panelHeight)
	tt.Frame()

	// Drag the newest card ("three", first) onto the pinboard's tab.
	card, ok := tt.Find("three")
	if !ok {
		t.Fatalf("no card: %q", tt.Texts())
	}
	tab, ok := tt.Find("工作")
	if !ok {
		t.Fatalf("no tab: %q", tt.Texts())
	}
	tt.Press(card.X+card.W/2, card.Y+card.H/2)
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		tt.Move(card.X+card.W/2+(tab.X+tab.W/2-card.X-card.W/2)*f, card.Y+card.H/2+(tab.Y+tab.H/2-card.Y-card.H/2)*f)
		tt.Frame()
	}
	tt.Release(tab.X+tab.W/2, tab.Y+tab.H/2)
	tt.Frame()
	tt.Frame()
	eventually(t, "pinning by drag", func() bool {
		it, _, _ := st.Item(ctx, ids[2])
		return it.ListID == pb.ID
	})

	// Pin the others, then drag "one" before "three" in the pinboard.
	st.Pin(ctx, ids[1], pb.ID)
	st.Pin(ctx, ids[0], pb.ID)
	p.list = pb.ID
	loadPanel(t, p)
	tt.Frame()
	if got := []string{p.items[0].Text, p.items[1].Text, p.items[2].Text}; got[0] != "three" || got[2] != "one" {
		t.Fatalf("pinboard order %v", got)
	}
	src, _ := tt.Find("one")
	dst, _ := tt.Find("three")
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		tt.Move(src.X+src.W/2+(dst.X+20-src.X-src.W/2)*f, src.Y+src.H/2)
		tt.Frame()
	}
	tt.Release(dst.X+20, src.Y+src.H/2)
	tt.Frame()
	eventually(t, "moving by drag", func() bool {
		loadPanel(t, p)
		return len(p.items) == 3 && p.items[0].Text == "one"
	})
}

// TestDroppedAt finds a native drag's target by where it was let go, as
// AppKit gives up drops on the panel a drag started from.
func TestDroppedAt(t *testing.T) {
	ctx := context.Background()
	p := testPanel(t)
	st := p.a.core.st
	id, _ := st.Insert(ctx, store.Item{Kind: store.KindText, Text: "x", Checksum: "x", Copied: time.Now()},
		store.Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte("x")}}}}})
	pb, _ := st.CreatePinboard(ctx, "工作", 4)
	loadPanel(t, p)
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			p.toolbar(c)
			p.strip(c)
		})
		p.trackRects(c)
	}
	tt := ui.NewTester(view, 1400, panelHeight)
	tt.Frame()
	tt.Frame()
	tab, ok := tt.Find("工作")
	if !ok {
		t.Fatal("no tab")
	}
	p.droppedAt(id, tab.X+tab.W/2, tab.Y+tab.H/2)
	eventually(t, "pinning by a drop on the tab", func() bool {
		it, _, _ := st.Item(ctx, id)
		return it.ListID == pb.ID
	})
}

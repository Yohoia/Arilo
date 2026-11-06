package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/macos"
	"arilo/internal/store"
)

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

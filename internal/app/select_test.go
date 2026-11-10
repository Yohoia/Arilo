package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

func TestSelectionAfterRefresh(t *testing.T) {
	items := []store.Item{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}}
	t.Run("new history item does not join selection", func(t *testing.T) {
		p := testPanel(t, items...)
		p.pickOne(1)
		p.pickToggle(3)
		p.items = append([]store.Item{{ID: 6}}, items...)
		p.prunePicked()
		if got := ids(p.selection()); !slices.Equal(got, []int64{2, 4}) {
			t.Fatalf("selection changed after new copy: %v", got)
		}
	})
	t.Run("deleted focus leaves the surviving selection", func(t *testing.T) {
		p := testPanel(t, items...)
		p.pickOne(1)
		p.pickToggle(3)
		p.items = []store.Item{items[0], items[1], items[2], items[4]}
		p.prunePicked()
		if got := ids(p.selection()); !slices.Equal(got, []int64{2}) {
			t.Fatalf("lost surviving selection: %v", got)
		}
	})
}

func TestSelectionKeyboard(t *testing.T) {
	items := []store.Item{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}}
	t.Run("cancel resets range anchor", func(t *testing.T) {
		p := testPanel(t, items...)
		p.pickOne(0)
		p.pickRange(3)
		p.pickNone()
		p.pickRange(4)
		if got := ids(p.selection()); !slices.Equal(got, []int64{4, 5}) {
			t.Fatalf("range extended from old anchor: %v", got)
		}
	})
	for _, tc := range []struct {
		name string
		key  ui.Key
		want int64
	}{
		{"home", ui.KeyHome, 1}, {"end", ui.KeyEnd, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testPanel(t, items...)
			p.pickOne(1)
			p.pickToggle(2)
			tt := ui.NewTester(func(c *ui.Context) { p.keys(c) }, 1200, panelHeight)
			tt.Key(0, tc.key)
			if got := ids(p.selection()); !slices.Equal(got, []int64{tc.want}) {
				t.Fatalf("navigation left extra cards selected: %v", got)
			}
		})
	}
}

func ids(its []store.Item) []int64 {
	out := make([]int64, len(its))
	for i, it := range its {
		out[i] = it.ID
	}
	return out
}

func TestSelection(t *testing.T) {
	now := time.Now()
	var items []store.Item
	for i := int64(1); i <= 5; i++ {
		items = append(items, store.Item{ID: i, Kind: store.KindText, Text: "x", Copied: now})
	}
	p := testPanel(t, items...)

	p.pickOne(1)
	if got := ids(p.selection()); len(got) != 1 || got[0] != 2 || p.multi() {
		t.Fatalf("one card: %v", got)
	}
	p.clickCard(3, ui.Super) // ⌘-click adds
	if got := ids(p.selection()); len(got) != 2 || got[0] != 2 || got[1] != 4 {
		t.Fatalf("⌘-click: %v", got)
	}
	p.clickCard(3, ui.Super) // and takes away
	if got := ids(p.selection()); len(got) != 1 || got[0] != 2 {
		t.Fatalf("⌘-click again: %v", got)
	}
	p.clickCard(4, ui.Shift) // ⇧-click: from the anchor (card 2, the keyboard's) to card 5
	if got := ids(p.selection()); len(got) != 4 || got[0] != 2 || got[3] != 5 {
		t.Fatalf("⇧-click: %v", got)
	}
	p.pickAll()
	if len(p.selection()) != 5 {
		t.Fatalf("⌘A: %v", ids(p.selection()))
	}
	p.items = p.items[:3] // two deleted elsewhere
	p.prunePicked()
	if len(p.selection()) != 3 {
		t.Fatalf("after pruning: %v", ids(p.selection()))
	}
	p.pickNone()
	if p.multi() {
		t.Fatal("still several after Escape")
	}
}

// TestWriteAll puts a selection of texts on the pasteboard as one text, a
// line each, in the order of the cards.
func TestWriteAll(t *testing.T) {
	ctx := context.Background()
	p := testPanel(t)
	c := p.a.core
	var its []store.Item
	for _, s := range []string{"第一", "second", "#5586F4"} {
		it, data, _ := capture.Classifier{}.Classify([]macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte(s)}}}})
		it.Copied = time.Now()
		id, err := c.st.Insert(ctx, it, data)
		if err != nil {
			t.Fatal(err)
		}
		it.ID = id
		its = append(its, it)
	}
	saved, _ := macos.Read()
	t.Cleanup(func() {
		if len(saved) > 0 {
			_, _ = macos.Write(saved)
		}
	})
	if err := c.writeAll(ctx, its, false); err != nil {
		t.Fatal(err)
	}
	got, _ := macos.Read()
	if b, _ := got[0].Get(capture.TypeText); string(b) != "第一\nsecond\n#5586F4" {
		t.Errorf("pasteboard text %q", b)
	}
	if id, own := capture.IsOwn(got); !own || id != its[0].ID {
		t.Errorf("not marked as Arilo's: %d %v", id, own)
	}
	// They come to the front in the cards' order, the first newest.
	h, _ := c.st.Items(ctx, store.Query{})
	if h[0].Text != "第一" || h[1].Text != "second" {
		t.Errorf("history order %q %q", h[0].Text, h[1].Text)
	}
}

func TestQuickPasteOnlyChosenCard(t *testing.T) {
	ctx := context.Background()
	p := testPanel(t)
	if err := p.a.core.set.Update(func(s *settings.Settings) { s.PasteTarget = settings.ToClipboard }); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"one", "two", "three"} {
		// Keep fixture timestamps before the paste, even when the whole
		// test runs within SQLite's millisecond timestamp resolution.
		it := store.Item{Kind: store.KindText, Text: text, Checksum: text, Copied: time.Now().Add(-time.Hour)}
		id, err := p.a.core.st.Insert(ctx, it, store.Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte(text)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		it.ID = id
		p.items = append(p.items, it)
	}
	saved, _ := macos.Read()
	t.Cleanup(func() {
		if len(saved) > 0 {
			_, _ = macos.Write(saved)
		}
	})
	p.pickAll()
	tt := ui.NewTester(func(c *ui.Context) { p.keys(c) }, 1200, panelHeight)
	tt.Key(ui.Super, ui.Key2)
	if got := ids(p.selection()); !slices.Equal(got, []int64{p.items[1].ID}) {
		t.Fatalf("quick paste retained selection: %v", got)
	}
	eventually(t, "quick paste of card two alone", func() bool {
		items, _ := macos.Read()
		text, ok := firstText(items)
		history, err := p.a.core.st.Items(ctx, store.Query{})
		return ok && text == "two" && err == nil && len(history) == 3 && history[0].ID == p.items[1].ID
	})
}

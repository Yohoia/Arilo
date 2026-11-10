package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/settings"
	"arilo/internal/store"
)

func testStack(t *testing.T, items ...store.Item) *stack {
	t.Helper()
	p := testPanel(t)
	s := &stack{a: p.a, thumbs: map[int64]*ui.Bitmap{}}
	for _, it := range items {
		s.accept(s.reserve(), it)
	}
	return s
}

func TestStackView(t *testing.T) {
	s := testStack(t)
	now := time.Now()
	tt := ui.NewTester(s.view, stackW, stackEmptyH)
	tt.Frame()
	if !tt.HasText("Arilo Stack") {
		t.Errorf("no title: %q", tt.Texts())
	}
	for _, it := range []store.Item{
		{ID: 1, Kind: store.KindText, Text: "第一项\n第二行", Copied: now},
		{ID: 2, Kind: store.KindLink, Text: "https://github.com/egoist/mygo", Meta: store.Meta{URL: "https://github.com/egoist/mygo", LinkTitle: "egoist/mygo"}, Copied: now},
		{ID: 3, Kind: store.KindColor, Text: "#5586F4", Meta: store.Meta{Color: "#5586F4"}, Copied: now},
	} {
		s.accept(s.reserve(), it)
	}
	tt.SetSize(stackW, stackTitleH+3*stackRowH+10)
	tt.Frame()
	for _, want := range []string{"第一项", "egoist/mygo", "#5586F4"} {
		if !tt.HasText(want) {
			t.Errorf("rows lack %q: %q", want, tt.Texts())
		}
	}
	// First copied first: the first item is the next, on top.
	if s.next() != 0 {
		t.Errorf("next %d, want 0", s.next())
	}
	if out := os.Getenv("ARILO_RENDER_DIR"); out != "" {
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			tt.Frame()
			name := "stack"
			if dark {
				name += "-dark"
			}
			f, _ := os.Create(filepath.Join(out, name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
	if label := stackLabel(s.items[0].Item); label != "第一项" {
		t.Errorf("label %q", label)
	}
}

func TestStackRepeatedCopiesRender(t *testing.T) {
	it := store.Item{ID: 1, Kind: store.KindText, Text: "copied twice"}
	s := testStack(t, it, it)
	tt := ui.NewTester(s.view, stackW, stackTitleH+2*stackRowH+10)
	tt.Frame()
	var n int
	for _, text := range tt.Texts() {
		if text == "copied twice" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("rendered %d copies, want 2", n)
	}
}

func TestStackOrderAndRemoveCopies(t *testing.T) {
	for _, direction := range []int{0, 1} {
		t.Run([]string{"FIFO", "LIFO"}[direction], func(t *testing.T) {
			s := testStack(t,
				store.Item{ID: 1, Text: "first occurrence"},
				store.Item{ID: 1, Text: "second occurrence"},
				store.Item{ID: 2, Text: "last copy"},
			)
			if err := s.a.core.set.Update(func(s *settings.Settings) { s.StackDirection = direction }); err != nil {
				t.Fatal(err)
			}
			want := 0
			if direction == 1 {
				want = 2
			}
			if s.next() != want {
				t.Fatalf("next %d, want %d", s.next(), want)
			}
			s.remove(1)
			if len(s.items) != 2 || s.items[0].Text != "first occurrence" || s.items[1].Text != "last copy" {
				t.Fatalf("removed another occurrence: %+v", s.items)
			}
			s.remove(-1)
			s.remove(99)
			if len(s.items) != 2 {
				t.Fatal("invalid index changed queue")
			}
		})
	}
}

func TestStackRemoveDuringRender(t *testing.T) {
	s := testStack(t,
		store.Item{ID: 1, Kind: store.KindText, Text: "first"},
		store.Item{ID: 2, Kind: store.KindText, Text: "second"},
		store.Item{ID: 3, Kind: store.KindText, Text: "third"},
	)
	tt := ui.NewTester(s.view, stackW, 250)
	r, ok := tt.Find("second")
	if !ok {
		t.Fatal("no second row")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(s.items) != 2 || s.items[0].ID != 1 || s.items[1].ID != 3 {
		t.Fatalf("wrong row removed: %+v", s.items)
	}
}

func TestStackPasteKeepsOriginalItem(t *testing.T) {
	s := testStack(t,
		store.Item{ID: 1, Text: "already pasted"},
		store.Item{ID: 2, Text: "second"},
		store.Item{ID: 3, Text: "last"},
	)
	// A real paste was FIFO. Before its delayed completion, the user
	// switches the direction, which must not change what was pasted.
	ticket := s.items[s.next()].ticket
	if err := s.a.core.set.Update(func(s *settings.Settings) { s.StackDirection = 1 }); err != nil {
		t.Fatal(err)
	}
	if !s.take(ticket) {
		t.Fatal("paste was lost")
	}
	if len(s.items) != 2 || s.items[0].ID != 2 || s.items[1].ID != 3 {
		t.Fatalf("removed another item after direction change: %+v", s.items)
	}
}

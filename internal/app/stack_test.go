package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/store"
)

func TestStackView(t *testing.T) {
	p := testPanel(t)
	s := &stack{a: p.a, thumbs: map[int64]*ui.Bitmap{}}
	now := time.Now()
	tt := ui.NewTester(s.view, stackW, stackEmptyH)
	tt.Frame()
	if !tt.HasText("Arilo Stack") {
		t.Errorf("no title: %q", tt.Texts())
	}
	s.items = []store.Item{
		{ID: 1, Kind: store.KindText, Text: "第一项\n第二行", Copied: now},
		{ID: 2, Kind: store.KindLink, Text: "https://github.com/egoist/mygo", Meta: store.Meta{URL: "https://github.com/egoist/mygo", LinkTitle: "egoist/mygo"}, Copied: now},
		{ID: 3, Kind: store.KindColor, Text: "#5586F4", Meta: store.Meta{Color: "#5586F4"}, Copied: now},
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
	if label := stackLabel(s.items[0]); label != "第一项" {
		t.Errorf("label %q", label)
	}
}

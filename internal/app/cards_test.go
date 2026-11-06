package app

import (
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/store"
)

// strip of the cards alone, as the panel lays them out.
func (p *panel) testView(c *ui.Context) {
	ui.Row(c).Fill().Padding(10).Gap(cardGap).AlignItems(ui.Start).Children(func() {
		for i := range p.items {
			p.card(c, i, 0)
		}
	})
}

func TestCardCorners(t *testing.T) {
	now := time.Now()
	p := testPanel(t,
		store.Item{ID: 1, Kind: store.KindColor, Text: "#5586F4", Meta: store.Meta{Color: "#5586F4"}, AppID: selfBundleID, Copied: now},
		store.Item{ID: 2, Kind: store.KindText, Text: "hello", Meta: store.Meta{Chars: 5}, AppID: selfBundleID, Copied: now},
	)
	p.sel = -1
	tt := ui.NewTester(p.testView, 2*cardW+3*cardGap, cardH+20)
	tt.Frame()
	img := tt.Image()
	if os.Getenv("ARILO_CARDS_PNG") != "" {
		f, _ := os.Create(os.Getenv("ARILO_CARDS_PNG"))
		png.Encode(f, img)
		f.Close()
	}
	s := float32(img.Bounds().Dx()) / float32(2*cardW+3*cardGap) // the tester's scale
	at := func(x, y float32) color.RGBA { return img.RGBAAt(int(x*s), int(y*s)) }
	blue := func(c color.RGBA) bool { return c.B > 200 && c.R < 140 }

	// The color card's bottom corners are round: its very corner is not
	// the color, a point a radius in is.
	x0, y0 := float32(10), float32(10)
	if c := at(x0+1, y0+cardH-1); blue(c) {
		t.Errorf("bottom-left corner of the color card is painted %v: not rounded", c)
	}
	if c := at(x0+cardW-1, y0+cardH-1); blue(c) {
		t.Errorf("bottom-right corner of the color card is painted %v: not rounded", c)
	}
	if c := at(x0+cardW/2, y0+cardH-10); !blue(c) {
		t.Errorf("color card body is %v, want the color", c)
	}

	// The app icon stays within the header: just below it, on the text
	// card's right, is the white body.
	x1 := x0 + cardW + cardGap
	for _, y := range []float32{headerH + 1, headerH + 4, headerH + 8} {
		if c := at(x1+cardW-20, y0+y); c.R < 240 || c.G < 240 || c.B < 240 {
			t.Errorf("below the header at %v pt the text card is %v, want white: the icon spills", y, c)
		}
	}
}

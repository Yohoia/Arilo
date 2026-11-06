package app

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"arilo/internal/capture"
	"arilo/internal/macos"
	"arilo/internal/store"
)

func TestRotate(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.Set(0, 0, color.NRGBA{R: 255, A: 255}) // red at the top left
	for turns, want := range map[int]image.Point{1: {1, 0}, 2: {2, 1}, 3: {0, 2}} {
		out := rotate(src, turns)
		if turns%2 == 1 && (out.Bounds().Dx() != 2 || out.Bounds().Dy() != 3) {
			t.Errorf("%d turns: size %v", turns, out.Bounds())
		}
		if r, _, _, _ := out.At(want.X, want.Y).RGBA(); r>>8 != 255 {
			t.Errorf("%d turns: red pixel not at %v", turns, want)
		}
	}
}

func TestTextData(t *testing.T) {
	plain, data := textData(richtext.NewText("hello world"))
	if plain.Kind != store.KindText || plain.Meta.Rich || len(data.Items[0].Reps) != 1 {
		t.Errorf("plain text: %+v, %d reps", plain, len(data.Items[0].Reps))
	}
	bold := richtext.NewText("hello").Format(0, 5, func(a *richtext.Attributes) { a.Weight = 700 })
	rich, data := textData(bold)
	if !rich.Meta.Rich || !data.Items[0].Has(capture.TypeHTML) {
		t.Errorf("bold text has no HTML: %+v", rich)
	}
	link, _ := textData(richtext.NewText("https://example.com"))
	if link.Kind != store.KindLink {
		t.Errorf("an edited URL is a %v, want a link", link.Kind)
	}
}

func TestSaveAndCreate(t *testing.T) {
	ctx := context.Background()
	p := testPanel(t)
	c := p.a.core
	c.ocr, c.link = make(chan int64, 8), make(chan int64, 8)
	id, err := c.st.Insert(ctx, store.Item{Kind: store.KindText, Text: "old", Checksum: "x", Copied: time.Now()},
		store.Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: capture.TypeText, Data: []byte("old")}}}}})
	if err != nil {
		t.Fatal(err)
	}
	it, _, _ := c.st.Item(ctx, id)
	if err := saveText(ctx, c, it, richtext.NewText("new text")); err != nil {
		t.Fatal(err)
	}
	it, _, _ = c.st.Item(ctx, id)
	d, _ := c.st.Data(ctx, id)
	if b, _ := d.Items[0].Get(capture.TypeText); it.Text != "new text" || string(b) != "new text" || it.Meta.Chars != 8 {
		t.Errorf("after saving: %+v, data %q", it, b)
	}

	if err := createText(ctx, c, store.History, richtext.NewText("created")); err != nil {
		t.Fatal(err)
	}
	if err := createText(ctx, c, store.History, richtext.NewText("created")); err != nil {
		t.Fatal(err)
	}
	items, _ := c.st.Items(ctx, store.Query{ListID: store.History})
	if len(items) != 2 || items[0].Text != "created" || items[0].AppID != selfBundleID {
		t.Errorf("after creating twice: %+v", items)
	}
}

// TestWindowsRender draws the editor and the preview, for a look with
// ARILO_RENDER_DIR set.
func TestWindowsRender(t *testing.T) {
	p := testPanel(t)
	out := os.Getenv("ARILO_RENDER_DIR")
	save := func(name string, tt *ui.Tester) {
		if out == "" {
			return
		}
		f, _ := os.Create(filepath.Join(out, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	text := "The quick brown fox jumps over the lazy dog"
	it := store.Item{ID: 1, Kind: store.KindText, Text: text, Meta: capture.TextMeta(text), Copied: time.Now()}

	ed := &editor{a: p.a, it: it, doc: richtext.NewDocument(richtext.NewText(text))}
	ed.orig = ed.doc.Text()
	tt := ui.NewTester(ed.view, 390, 316)
	tt.Frame()
	for _, want := range []string{"取消", "保存", "43 个字符 · 9 单词 · 1 行"} {
		if !tt.HasText(want) {
			t.Errorf("editor lacks %q: %q", want, tt.Texts())
		}
	}
	save("edit-text", tt)

	nw := &editor{a: p.a, it: store.Item{Kind: store.KindText}, doc: richtext.NewDocument(richtext.NewText(""))}
	tt = ui.NewTester(nw.view, 500, 360)
	tt.Frame()
	if !tt.HasText("创建") {
		t.Errorf("new item editor lacks Create: %q", tt.Texts())
	}
	save("new-text", tt)

	pv := &preview{a: p.a, it: it, doc: richtext.NewDocument(richtext.NewText(text))}
	tt = ui.NewTester(pv.view, 416, 342)
	tt.Frame()
	if !tt.HasText("43 个字符 · 9 单词 · 1 行") || !tt.HasText("编辑") {
		t.Errorf("preview texts %q", tt.Texts())
	}
	save("preview-text", tt)

	col := store.Item{ID: 2, Kind: store.KindColor, Text: "#5586F4", Meta: store.Meta{Color: "#5586F4"}}
	pv = &preview{a: p.a, it: col}
	tt = ui.NewTester(pv.view, 320, 300)
	tt.SetDark(true)
	tt.Frame()
	save("preview-color-dark", tt)
}

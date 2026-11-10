package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// testPanel is a panel of fixed items, without a window or a pasteboard.
func testPanel(t *testing.T, items ...store.Item) *panel {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "arilo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &core{st: st, set: settings.Load(filepath.Join(dir, "settings.json")), apps: map[string]store.App{}}
	a := &arilo{core: c, selfColor: "#E98D2F"}
	p := &panel{a: a, thumbs: map[int64]*thumb{}, icons: map[string]*ui.Bitmap{}, items: items, loaded: true}
	p.initHandles()
	p.openerCache = map[string][]macos.Opener{}
	p.picked = map[int64]bool{}
	a.panel = p
	return p
}

// loadPanel fills a test panel from its store, as reload does.
func loadPanel(t *testing.T, p *panel) {
	t.Helper()
	ctx := context.Background()
	p.pinboards, _ = p.a.core.st.Pinboards(ctx)
	q := store.Query{ListID: p.list, Light: true}
	p.items, _ = p.a.core.st.Items(ctx, q)
	p.loaded = true
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("%s did not happen", what)
}

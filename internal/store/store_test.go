package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"arilo/internal/macos"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "arilo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func textData(s string) Data {
	return Data{Items: []macos.Item{{Reps: []macos.Rep{{Type: "public.utf8-plain-text", Data: []byte(s)}}}}}
}

func TestHistoryAndPinboards(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	now := time.Now()

	old, err := s.Insert(ctx, Item{Kind: KindText, Text: "旧的内容", Checksum: "a", Copied: now.Add(-48 * time.Hour)}, textData("旧的内容"))
	if err != nil {
		t.Fatal(err)
	}
	link, err := s.Insert(ctx, Item{Kind: KindLink, Text: "https://github.com/egoist/mygo", Checksum: "b", Copied: now,
		Meta: Meta{URL: "https://github.com/egoist/mygo", LinkTitle: "MyGo desktop apps"}}, textData("https://github.com/egoist/mygo"))
	if err != nil {
		t.Fatal(err)
	}

	items, err := s.Items(ctx, Query{ListID: History})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != link {
		t.Fatalf("history %+v: want the link first", items)
	}

	// Search matches text, a link's page title, and filters by kind.
	for q, want := range map[string]int{"旧的": 1, "desktop": 1, "github": 1, "nothing": 0, "": 2} {
		got, err := s.Items(ctx, Query{ListID: History, Text: q})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("search %q: %d items, want %d", q, len(got), want)
		}
	}
	got, _ := s.Items(ctx, Query{ListID: History, Kinds: []Kind{KindLink}})
	if len(got) != 1 {
		t.Errorf("link filter: %d items", len(got))
	}

	// Copying the old text again brings it to the front.
	if err := s.Touch(ctx, old, "com.apple.Safari", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Items(ctx, Query{ListID: History})
	if items[0].ID != old || items[0].AppID != "com.apple.Safari" {
		t.Errorf("after touch: %+v", items[0])
	}

	// Pinning moves; the history still shows the item; erasing the
	// history leaves it.
	pb, err := s.CreatePinboard(ctx, "未命名", 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Pin(ctx, link, pb.ID); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Items(ctx, Query{ListID: History}); len(h) != 2 {
		t.Errorf("history shows %d items, want 2 with the pinned one", len(h))
	}
	if dup, ok, _ := s.FindByChecksum(ctx, "b"); !ok || dup.ListID != pb.ID {
		t.Errorf("checksum lookup %+v", dup)
	}
	if err := s.EraseHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Items(ctx, Query{ListID: History}); len(h) != 1 || h[0].ID != link {
		t.Errorf("history after erasing: %+v", h)
	}
	p, _ := s.Items(ctx, Query{ListID: pb.ID})
	if len(p) != 1 || p[0].Meta.LinkTitle != "MyGo desktop apps" {
		t.Fatalf("pinboard %+v", p)
	}
	d, err := s.Data(ctx, p[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := d.Items[0].Get("public.utf8-plain-text"); string(b) != "https://github.com/egoist/mygo" {
		t.Errorf("pinned data %q", b)
	}

	// Retention prunes the history only.
	if _, err := s.Insert(ctx, Item{Kind: KindText, Text: "x", Checksum: "c", Copied: now.Add(-40 * 24 * time.Hour)}, textData("x")); err != nil {
		t.Fatal(err)
	}
	n, err := s.PruneHistory(ctx, now.Add(-30*24*time.Hour))
	if err != nil || n != 1 {
		t.Errorf("pruned %d (%v), want 1", n, err)
	}
	if err := s.Pin(ctx, link, History); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Items(ctx, Query{ListID: pb.ID}); len(p) != 0 {
		t.Errorf("pinboard after unpinning: %+v", p)
	}

	if err := s.DeletePinboard(ctx, pb.ID); err != nil {
		t.Fatal(err)
	}
	if pbs, _ := s.Pinboards(ctx); len(pbs) != 0 {
		t.Errorf("pinboards %+v after delete", pbs)
	}
}

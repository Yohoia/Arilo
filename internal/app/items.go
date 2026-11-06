package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"arilo/internal/capture"
	"arilo/internal/l10n"
	"arilo/internal/store"
)

// kindTitle names an item by its kind, as its header does without a name.
func kindTitle(it store.Item) string {
	switch it.Kind {
	case store.KindText:
		return l10n.T("general.text")
	case store.KindLink:
		return l10n.T("general.link")
	case store.KindImage:
		return l10n.T("general.image")
	case store.KindFile:
		return l10n.Files(len(it.Meta.Paths))
	case store.KindColor:
		return l10n.T("general.color")
	}
	return l10n.T("general.unknown")
}

func itemTitle(it store.Item) string {
	if it.Title != "" {
		return it.Title
	}
	return kindTitle(it)
}

func footerLabel(it store.Item) string {
	switch it.Kind {
	case store.KindText:
		return l10n.Chars(it.Meta.Chars)
	case store.KindLink:
		if u, err := url.Parse(it.Meta.URL); err == nil {
			return strings.TrimPrefix(u.Host, "www.")
		}
	case store.KindImage:
		return fmt.Sprintf("%d × %d", it.Meta.Width, it.Meta.Height)
	case store.KindFile:
		if len(it.Meta.Paths) == 1 {
			return filepath.Base(it.Meta.Paths[0])
		}
		return l10n.T("general.multiple-files")
	case store.KindUnknown:
		return l10n.T("general.preview-unavailable.title")
	}
	return ""
}

// previewText keeps what a card can show of a long text: its first eight
// lines, tabs as spaces; the card wraps and clamps them.
func previewText(s string) string {
	lines := strings.SplitN(s, "\n", 9)
	if len(lines) > 8 {
		lines = lines[:8]
	}
	for i, l := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(l, "\t", "    "), " \r")
	}
	return strings.Join(lines, "\n")
}

// validHex returns a color ui.Hex can take, gray for anything else.
func validHex(s string) string {
	ok := len(s) == 7 || len(s) == 9
	for i, r := range s {
		if i == 0 {
			ok = ok && r == '#'
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			ok = false
		}
	}
	if !ok {
		return "#8E8E93"
	}
	return s
}

func editable(it store.Item) bool { return it.Kind == store.KindText || it.Kind == store.KindImage }

// itemRichText is an item's text with its formatting, from its HTML or
// RTF when it was copied with them.
func itemRichText(data store.Data, it store.Item) richtext.Text {
	if len(data.Items) > 0 {
		first := data.Items[0]
		if b, ok := first.Get(capture.TypeHTML); ok && len(b) > 0 {
			if t := richtext.ParseHTML(string(b)); strings.TrimSpace(t.PlainText()) != "" {
				return t
			}
		}
		if b, ok := first.Get(capture.TypeRTF); ok && len(b) > 0 {
			if t := richtext.ParseRTF(b); strings.TrimSpace(t.PlainText()) != "" {
				return t
			}
		}
		if b, ok := first.Get(capture.TypeText); ok {
			return richtext.NewText(string(b))
		}
	}
	return richtext.NewText(it.Text)
}

// fullImage decodes the image of an item's pasteboard data.
func fullImage(data store.Data) *ui.Bitmap {
	if len(data.Items) == 0 {
		return nil
	}
	for _, t := range []string{capture.TypePNG, capture.TypeTIFF, capture.TypeJPEG, capture.TypeHEIC} {
		if b, ok := data.Items[0].Get(t); ok {
			if bm := decodeAny(b); bm != nil {
				return bm
			}
		}
	}
	return nil
}

// decodeAny decodes an image Go reads, or one AppKit converts to PNG.
func decodeAny(b []byte) *ui.Bitmap {
	if bm, err := ui.DecodeBitmap(b); err == nil {
		return bm
	}
	if png, _, _, ok := capture.ToPNG(b); ok {
		if bm, err := ui.DecodeBitmap(png); err == nil {
			return bm
		}
	}
	return nil
}

func readFile(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > 64<<20 {
		return nil, fmt.Errorf("%s is too large to preview", path)
	}
	return os.ReadFile(path)
}

func imageRepOf(it interface{ Get(string) ([]byte, bool) }) ([]byte, bool) {
	for _, t := range []string{capture.TypeTIFF, capture.TypeJPEG, capture.TypeHEIC} {
		if b, ok := it.Get(t); ok {
			return b, true
		}
	}
	return nil, false
}

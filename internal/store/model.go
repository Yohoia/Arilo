// Package store keeps Arilo's clipboard history and pinboards in SQLite.
//
// Every item belongs to one list: the clipboard history, or a pinboard the
// user pinned it to. The history shows every item, newest first, those of
// pinboards in their pinboard's color; a pinboard shows its own, in the
// order the user sets. The history's retention and erasing remove only
// the items that are not pinned.
package store

import (
	"strings"
	"time"

	"arilo/internal/macos"
)

// Kind is what an item holds, as Paste tells them apart.
type Kind int

const (
	KindText Kind = iota + 1
	KindLink
	KindImage
	KindFile
	KindColor
	KindUnknown
)

// History is the ListID of items in no pinboard, and the Query of every
// item; pinboards have IDs > 0.
const History int64 = 0

// PinboardColors are the eight colors a pinboard can take, in the order
// its menu shows them (Paste's palette).
var PinboardColors = []string{"#DA5648", "#E98D2F", "#EDB232", "#66C263", "#6A9DEE", "#A45DD5", "#E55465", "#848488"}

// Pinboard is a named, colored list of pinned items.
type Pinboard struct {
	ID       int64
	Name     string
	Color    int // index into PinboardColors
	Position int
}

// App is an application items were copied from.
type App struct {
	BundleID string
	Name     string
	Color    string // #RRGGBB, the dominant color of its icon
	Icon     []byte // PNG, 64×64 pixels
}

// Item is one entry of the history or of a pinboard. Its pasteboard data,
// which can be large, is loaded apart (Store.Data).
type Item struct {
	ID       int64
	ListID   int64 // History or a pinboard
	Kind     Kind
	Title    string // the user's name for it, or ""
	Text     string // what search matches, and the preview of text
	Meta     Meta
	Preview  []byte // PNG thumbnail of an image, or a link's page image
	Checksum string
	AppID    string // bundle identifier of the source app
	Order    float64
	Created  time.Time
	Copied   time.Time // last copied; history is sorted by it
}

// Meta holds what each kind shows beyond its text.
type Meta struct {
	// Text
	Chars int  `json:"chars,omitempty"`
	Words int  `json:"words,omitempty"`
	Lines int  `json:"lines,omitempty"`
	Rich  bool `json:"rich,omitempty"` // has RTF or HTML

	// Image
	Width   int    `json:"w,omitempty"`
	Height  int    `json:"h,omitempty"`
	OCR     string `json:"ocr,omitempty"`
	OCRDone bool   `json:"ocrDone,omitempty"`

	// File
	Paths []string `json:"paths,omitempty"`
	Size  int64    `json:"size,omitempty"`

	// Color, as #RRGGBB or #RRGGBBAA
	Color string `json:"color,omitempty"`

	// Link
	URL         string `json:"url,omitempty"`
	LinkTitle   string `json:"linkTitle,omitempty"`
	LinkDesc    string `json:"linkDesc,omitempty"`
	LinkFetched bool   `json:"linkFetched,omitempty"`
}

// Data is the pasteboard content of an item, every representation of every
// item it was copied with, to put back on the pasteboard as it was.
type Data struct {
	Items []macos.Item
}

// SearchText is what a search matches an item against: its text, its
// name, a link's page title and an image's recognized text.
func (it Item) SearchText() string {
	parts := []string{it.Text, it.Title, it.Meta.LinkTitle, it.Meta.OCR, it.Meta.URL}
	for _, p := range it.Meta.Paths {
		parts = append(parts, p)
	}
	return strings.Join(parts, "\n")
}

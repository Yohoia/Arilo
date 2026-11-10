//go:build darwin

package macos

import (
	"errors"
	"sync"
)

// The watcher and paste jobs share AppKit's general pasteboard object.
// Keep its operations and autorelease pools from overlapping across threads.
var pasteboardMu sync.Mutex

func enterPasteboard() func() {
	pasteboardMu.Lock()
	leave := enter()
	return func() {
		leave()
		pasteboardMu.Unlock()
	}
}

// Rep is one representation of a pasteboard item: its type, a UTI such as
// public.utf8-plain-text, and its bytes.
type Rep struct {
	Type string `json:"t"`
	Data []byte `json:"d"`
}

// Item is one item of the pasteboard with all of its representations, in
// the order the source app offered them (its preferred first).
type Item struct {
	Reps []Rep `json:"r"`
}

// Get returns the bytes of the item's representation of type t.
func (it Item) Get(t string) ([]byte, bool) {
	for _, r := range it.Reps {
		if r.Type == t {
			return r.Data, true
		}
	}
	return nil, false
}

// Has reports whether the item offers type t.
func (it Item) Has(t string) bool {
	_, ok := it.Get(t)
	return ok
}

func generalPasteboard() id {
	return send(class("NSPasteboard"), "generalPasteboard")
}

// ChangeCount returns the general pasteboard's change count, which grows
// with every write by any app. It is cheap: poll it.
func ChangeCount() int {
	defer enterPasteboard()()
	return sendInt(generalPasteboard(), "changeCount")
}

// Types returns the types the pasteboard offers, of all its items, without
// reading their data.
func Types() []string {
	defer enterPasteboard()()
	return goStrings(send(generalPasteboard(), "types"))
}

// MaxRepBytes bounds a representation Read copies; larger ones (a huge
// TIFF a screenshot tool leaves) are skipped, keeping the history small.
const MaxRepBytes = 64 << 20

// Read returns every item of the general pasteboard with every
// representation it offers, and the change count it read them at. Types
// whose data the source provides lazily are requested now.
func Read() ([]Item, int) {
	defer enterPasteboard()()
	pb := generalPasteboard()
	count := sendInt(pb, "changeCount")
	arr := send(pb, "pasteboardItems")
	if arr == 0 {
		return nil, count
	}
	n := sendUint(arr, "count")
	items := make([]Item, 0, n)
	for i := uint(0); i < n; i++ {
		pi := send(arr, "objectAtIndex:", i)
		var it Item
		for _, t := range goStrings(send(pi, "types")) {
			if skipType(t) {
				continue
			}
			d := send(pi, "dataForType:", nsString(t))
			if d == 0 {
				continue
			}
			if sendUint(d, "length") > MaxRepBytes {
				continue
			}
			it.Reps = append(it.Reps, Rep{Type: t, Data: goBytes(d)})
		}
		if len(it.Reps) > 0 {
			items = append(items, it)
		}
	}
	return items, count
}

// skipType leaves out dynamic types (dyn.…), which only restate others for
// old apps, and are often large.
func skipType(t string) bool {
	return len(t) > 4 && t[:4] == "dyn."
}

// ErrWrite is returned when the pasteboard refused the items.
var ErrWrite = errors.New("macos: the pasteboard refused the items")

// Write replaces the general pasteboard's contents with items and returns
// the new change count, which the caller remembers so that it does not
// record its own write as a copy.
func Write(items []Item) (int, error) {
	defer enterPasteboard()()
	pb := generalPasteboard()
	sendInt(pb, "clearContents")
	objs := make([]id, 0, len(items))
	for _, it := range items {
		pi := send(send(class("NSPasteboardItem"), "alloc"), "init")
		pi = send(pi, "autorelease")
		for _, r := range it.Reps {
			sendBool(pi, "setData:forType:", nsData(r.Data), nsString(r.Type))
		}
		objs = append(objs, pi)
	}
	if !sendBool(pb, "writeObjects:", nsArray(objs...)) {
		return sendInt(pb, "changeCount"), ErrWrite
	}
	return sendInt(pb, "changeCount"), nil
}

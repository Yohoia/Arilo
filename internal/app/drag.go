package app

import (
	"context"
	"image"
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"arilo/internal/capture"
	"arilo/internal/store"
)

// dragged is a card being dragged within the panel: onto a pinboard's tab
// to pin it there, onto the clipboard's to unpin it, or within a pinboard
// to move it.
type dragged struct{ ID int64 }

// dragData is what a card gives the app it is dropped on: its content as
// it was copied, in the formats MyGo carries across apps.
func (p *panel) dragData(it store.Item) transfer.Data {
	p.a.keepPanel = true // the drag leaves the panel, which must stay
	if sel := p.selection(); len(sel) > 1 && slices.ContainsFunc(sel, func(s store.Item) bool { return s.ID == it.ID }) {
		return p.dragDataOf(sel)
	}
	return p.dragDataOne(it)
}

// dragDataOf joins textual cards by lines. A selection containing other
// kinds keeps each card's native formats, in the order of the cards.
func (p *panel) dragDataOf(its []store.Item) transfer.Data {
	allText := len(its) > 0
	for _, it := range its {
		allText = allText && textual(it)
	}
	if allText {
		texts := make([]string, len(its))
		for i, it := range its {
			texts[i] = it.Text
		}
		return transfer.TextData(strings.Join(texts, "\n"))
	}
	var items []transfer.Item
	for _, it := range its {
		items = append(items, p.dragDataOne(it).Items()...)
	}
	return transfer.New(items...)
}

func (p *panel) dragDataOne(it store.Item) transfer.Data {
	switch it.Kind {
	case store.KindFile:
		if d, err := transfer.FileData(it.Meta.Paths...); err == nil {
			return d
		}
	case store.KindLink:
		if d, err := transfer.URLData(it.Meta.URL); err == nil {
			return d
		}
	case store.KindColor:
		return transfer.TextData(it.Text)
	}
	data, err := p.a.core.st.Data(context.Background(), it.ID)
	if err != nil || len(data.Items) == 0 {
		log.Print("drag: ", err)
		return transfer.TextData(it.Text)
	}
	first := data.Items[0]
	var reps []transfer.Representation
	add := func(f transfer.Format, uti string) {
		if b, ok := first.Get(uti); ok {
			reps = append(reps, transfer.Bytes(f, b))
		}
	}
	switch it.Kind {
	case store.KindImage:
		if b, ok := first.Get(capture.TypePNG); ok {
			reps = append(reps, transfer.Bytes(transfer.PNG, b))
		} else if img, ok := imageRepOf(first); ok {
			if png, _, _, ok := capture.ToPNG(img); ok {
				reps = append(reps, transfer.Bytes(transfer.PNG, png))
			}
		}
	default:
		add(transfer.Text, capture.TypeText)
		add(transfer.HTML, capture.TypeHTML)
		add("text/rtf", capture.TypeRTF)
	}
	if len(reps) == 0 {
		return transfer.TextData(it.Text)
	}
	return transfer.New(transfer.NewItem(reps...))
}

// dragEnded finishes a card's system drag. AppKit gives up a drop on the
// panel the drag started from, a nonactivating panel, so a card let go on
// a tab or another card is found here by where it was let go; one let go
// in another app hides the panel.
func (p *panel) dragEnded(id int64) func(transfer.Result) {
	return func(r transfer.Result) {
		p.a.keepPanel = false
		if r.Escaped {
			return
		}
		b := p.win.Bounds()
		if !image.Pt(r.Point.X, r.Point.Y).In(image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)) {
			if !r.Canceled {
				p.hide()
			}
			return
		}
		p.droppedAt(id, float32(r.Point.X-b.X), float32(r.Point.Y-b.Y))
	}
}

// droppedAt does what a card let go at x, y of the panel asks: on a tab,
// pin it there; on a card of the pinboard shown, move it before that one.
func (p *panel) droppedAt(id int64, x, y float32) {
	it, ok := p.itemByID(id)
	if !ok {
		return
	}
	for list, r := range p.tabRect {
		if r.Contains(x, y) {
			p.pinDragged(it, list)
			return
		}
	}
	if p.list == store.History || p.query != "" {
		return
	}
	for other, r := range p.cardRect {
		if other != id && r.Contains(x, y) {
			p.moveBefore(id, other)
			return
		}
	}
}

// moveBefore moves an item of the pinboard shown before another, or to
// the end when before is 0.
func (p *panel) moveBefore(id, before int64) {
	if id == before {
		return
	}
	var order float64
	var at = -1
	for i, it := range p.items {
		if it.ID == before {
			at = i
		}
	}
	switch {
	case at < 0 && len(p.items) > 0:
		order = p.items[len(p.items)-1].Order + 1
	case at == 0:
		order = p.items[0].Order - 1
	case at > 0:
		prev := p.items[at-1]
		if prev.ID == id && at >= 2 {
			prev = p.items[at-2]
		} else if prev.ID == id {
			return // already just before it
		}
		order = (prev.Order + p.items[at].Order) / 2
	}
	go func() {
		if err := p.a.core.st.SetOrder(context.Background(), id, order); err != nil {
			log.Print("move: ", err)
		}
		p.update(p.reload)
	}()
}

// tabDrop makes a list's tab take a dragged card: a pinboard's pins it,
// the clipboard's unpins it.
func (p *panel) tabDrop(c *ui.Context, tab ui.Element, list int64) {
	if d, over := ui.DragOver[dragged](tab); over {
		if it, ok := p.itemByID(d.ID); ok && it.ListID != list {
			tab.Border(2, pal(c.Theme()).ring)
		}
	}
	if d, ok := ui.Drop[dragged](tab); ok {
		if it, ok := p.itemByID(d.ID); ok {
			p.pinDragged(it, list)
		}
	}
}

// pinDragged pins a dragged card, or all the chosen cards when it is one
// of them, to a list.
func (p *panel) pinDragged(it store.Item, list int64) {
	if p.multi() && slices.ContainsFunc(p.selection(), func(s store.Item) bool { return s.ID == it.ID }) {
		p.pinSelection(list)
		return
	}
	if it.ListID != list {
		p.pin(it, list)
	}
}

// cardDrop lets a pinboard's card take another of the pinboard, which
// moves before it.
func (p *panel) cardDrop(c *ui.Context, card ui.Element, it store.Item) bool {
	if p.list == store.History || p.query != "" {
		return false
	}
	over := false
	if d, ok := ui.DragOver[dragged](card); ok && d.ID != it.ID {
		over = true
	}
	if d, ok := ui.Drop[dragged](card); ok && d.ID != it.ID {
		p.moveBefore(d.ID, it.ID)
	}
	return over
}

func (p *panel) itemByID(id int64) (store.Item, bool) {
	for _, it := range p.items {
		if it.ID == id {
			return it, true
		}
	}
	return store.Item{}, false
}

// handle returns the handle of a tab or a card, made the first time.
func handleOf(m map[int64]*ui.Handle, id int64) *ui.Handle {
	h := m[id]
	if h == nil {
		h = &ui.Handle{}
		m[id] = h
	}
	return h
}

// trackRects keeps where the tabs and the cards in view are, from the
// frame drawn, for drops found by where they were let go (dragEnded).
func (p *panel) trackRects(c *ui.Context) {
	for _, m := range []struct {
		h map[int64]*ui.Handle
		r map[int64]ui.Rect
	}{{p.tabH, p.tabRect}, {p.cardH, p.cardRect}} {
		for id, h := range m.h {
			if b := h.Bounds(c); b.W > 0 {
				m.r[id] = b
			} else {
				delete(m.r, id)
			}
		}
	}
}

// forgetHandles drops those of items and pinboards no longer shown.
func (p *panel) forgetHandles() {
	keep := map[int64]bool{}
	for _, it := range p.items {
		keep[it.ID] = true
	}
	for id := range p.cardH {
		if !keep[id] {
			delete(p.cardH, id)
			delete(p.cardRect, id)
		}
	}
	keep = map[int64]bool{store.History: true}
	for _, b := range p.pinboards {
		keep[b.ID] = true
	}
	for id := range p.tabH {
		if !keep[id] {
			delete(p.tabH, id)
			delete(p.tabRect, id)
		}
	}
}

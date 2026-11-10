package app

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/store"
)

// Several cards are chosen together, as in Paste: ⌘-click adds or takes
// one away, ⇧-click and ⇧-arrows choose the cards between, ⌘A all of
// them. A paste, a copy, a pin or a deletion then acts on all of them.
// p.sel stays the card the keyboard is on; p.picked holds the others
// chosen with it, and is empty when one card alone is chosen.

// isPicked reports whether the card of an item is chosen.
func (p *panel) isPicked(i int) bool {
	if len(p.picked) > 0 {
		return i >= 0 && i < len(p.items) && p.picked[p.items[i].ID]
	}
	return i == p.sel && i >= 0 && i < len(p.items)
}

// selection returns the items acted on, in the order of the cards: the
// chosen ones, or the current one alone.
func (p *panel) selection() []store.Item {
	if len(p.picked) == 0 {
		if it, ok := p.current(); ok {
			return []store.Item{it}
		}
		return nil
	}
	var out []store.Item
	for i, it := range p.items {
		if p.isPicked(i) {
			out = append(out, it)
		}
	}
	return out
}

func (p *panel) multi() bool { return len(p.selection()) > 1 }

// pickOne makes a card the only one chosen.
func (p *panel) pickOne(i int) {
	p.sel, p.anchor = i, i
	clear(p.picked)
}

// pickToggle adds a card to the chosen ones, or takes it away (⌘-click).
func (p *panel) pickToggle(i int) {
	if i < 0 || i >= len(p.items) {
		return
	}
	if len(p.picked) == 0 && p.sel >= 0 && p.sel < len(p.items) {
		p.picked[p.items[p.sel].ID] = true
	}
	id := p.items[i].ID
	if p.picked[id] {
		delete(p.picked, id)
		if i == p.sel {
			// The keyboard moves to another chosen card, if one is left.
			for j, it := range p.items {
				if p.picked[it.ID] {
					p.sel = j
					break
				}
			}
		}
	} else {
		p.picked[id] = true
		p.sel = i
	}
	// ⇧ chooses from the card the keyboard is on: the one added, or, when
	// one was taken away, the one the keyboard moved to.
	p.anchor = p.sel
	if len(p.picked) == 1 {
		clear(p.picked)
	}
}

// pickRange chooses the cards from the anchor to i (⇧-click, ⇧-arrows).
func (p *panel) pickRange(i int) {
	if i < 0 || i >= len(p.items) {
		return
	}
	a := max(0, min(p.anchor, len(p.items)-1))
	clear(p.picked)
	for j := min(a, i); j <= max(a, i); j++ {
		p.picked[p.items[j].ID] = true
	}
	p.sel = i
	if len(p.picked) == 1 {
		clear(p.picked)
	}
}

func (p *panel) pickAll() {
	for _, it := range p.items {
		p.picked[it.ID] = true
	}
	if len(p.picked) == 1 {
		clear(p.picked)
	}
}

func (p *panel) pickNone() { p.pickOne(p.sel) }

// prunePicked forgets chosen items no longer shown.
func (p *panel) prunePicked() {
	for id := range p.picked {
		if _, ok := p.itemByID(id); !ok {
			delete(p.picked, id)
		}
	}
	// A refresh can move the focused index onto an unselected card, or
	// remove the focused card. Keep the focus within the surviving set.
	if len(p.picked) > 0 {
		if it, ok := p.current(); !ok || !p.picked[it.ID] {
			for i, it := range p.items {
				if p.picked[it.ID] {
					p.sel = i
					break
				}
			}
		}
	}
	if len(p.picked) == 1 {
		clear(p.picked)
	}
	if !p.isPicked(p.anchor) {
		p.anchor = p.sel
	}
}

// clickCard chooses a card as a click with mods does.
func (p *panel) clickCard(i int, mods ui.Modifiers) {
	switch {
	case mods&ui.Super != 0:
		p.pickToggle(i)
	case mods&ui.Shift != 0:
		p.pickRange(i)
	default:
		p.pickOne(i)
	}
}

// deleteSelection deletes the chosen items, asking first when they are
// several.
func (p *panel) deleteSelection() {
	its := p.selection()
	if len(its) == 0 {
		return
	}
	if len(its) == 1 {
		p.delete(its[0])
		return
	}
	ids := make([]int64, len(its))
	for i, it := range its {
		ids[i] = it.ID
	}
	p.a.keepPanel = true
	go func() {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: p.win, Type: mygo.MessageWarning,
			Message:       l10n.F("alert.delete-selected-items.title", len(ids)),
			Detail:        l10n.T("alert.delete-selected-items.text"),
			Buttons:       []string{l10n.T("general.action.cancel"), l10n.T("general.action.delete")},
			DefaultButton: 1, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if res.Button == 1 {
			if err := p.a.core.st.Delete(context.Background(), ids...); err != nil {
				log.Print("delete: ", err)
			}
		}
		p.update(func() {
			p.a.keepPanel = false
			if res.Button == 1 {
				p.pickNone()
				p.reload()
			}
			p.rootH.Focus()
		})
	}()
}

// pinSelection moves the chosen items to a pinboard, or out of one.
func (p *panel) pinSelection(board int64) {
	its := slices.DeleteFunc(p.selection(), func(it store.Item) bool { return it.ListID == board })
	go func() {
		ctx := context.Background()
		for _, it := range its {
			if err := p.a.core.st.Pin(ctx, it.ID, board); err != nil {
				log.Print("pin: ", err)
			}
		}
		p.update(p.reload)
	}()
}

// pickedLabel is the toolbar's "已选 3 项", or "" for one card.
func (p *panel) pickedLabel() string {
	if n := len(p.selection()); n > 1 {
		return l10n.F("general.selected-format", fmt.Sprint(n))
	}
	return ""
}

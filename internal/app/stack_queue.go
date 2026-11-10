package app

import (
	"cmp"
	"slices"

	"arilo/internal/store"
)

// A ticket names one copy in one opening of Stack. History IDs can repeat;
// tickets cannot, even when a delayed callback outlives the palette.
type stackTicket struct{ session, sequence uint64 }

type stackEntry struct {
	store.Item
	ticket stackTicket
}

// stackQueue is kept on the main thread. Reserving before an asynchronous
// history lookup preserves copy order when those lookups complete out of order.
type stackQueue struct {
	items             []stackEntry
	session, sequence uint64
}

func (q *stackQueue) reset() {
	q.session++
	q.items = nil
}

func (q *stackQueue) reserve() stackTicket {
	q.sequence++
	return stackTicket{q.session, q.sequence}
}

func (q *stackQueue) accept(ticket stackTicket, it store.Item) bool {
	if ticket.session != q.session {
		return false
	}
	i, found := slices.BinarySearchFunc(q.items, ticket.sequence, func(e stackEntry, sequence uint64) int {
		return cmp.Compare(e.ticket.sequence, sequence)
	})
	if found {
		return false
	}
	q.items = slices.Insert(q.items, i, stackEntry{Item: it, ticket: ticket})
	return true
}

// take removes only the occurrence actually pasted, independent of later
// direction changes, manual removals, new copies, or a reopened palette.
func (q *stackQueue) take(ticket stackTicket) bool {
	if ticket.session != q.session {
		return false
	}
	i, found := slices.BinarySearchFunc(q.items, ticket.sequence, func(e stackEntry, sequence uint64) int {
		return cmp.Compare(e.ticket.sequence, sequence)
	})
	if !found {
		return false
	}
	q.items = slices.Delete(q.items, i, i+1)
	return true
}

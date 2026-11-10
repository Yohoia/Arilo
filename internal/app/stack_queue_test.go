package app

import (
	"slices"
	"testing"

	"arilo/internal/store"
)

func queueIDs(q *stackQueue) []int64 {
	var ids []int64
	for _, entry := range q.items {
		ids = append(ids, entry.ID)
	}
	return ids
}

func TestStackQueueLookupOrder(t *testing.T) {
	var q stackQueue
	first, second, third := q.reserve(), q.reserve(), q.reserve()
	// Database lookups can finish in a different order than copies.
	q.accept(third, store.Item{ID: 3})
	q.accept(first, store.Item{ID: 1})
	q.accept(second, store.Item{ID: 2})
	if got := queueIDs(&q); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("copy order changed: %v", got)
	}
}

func TestStackQueueOldCallbacksAfterReopen(t *testing.T) {
	var q stackQueue
	pendingLookup, pendingPaste := q.reserve(), q.reserve()
	q.accept(pendingPaste, store.Item{ID: 1})
	q.reset()
	current := q.reserve()
	q.accept(current, store.Item{ID: 1}) // same history item, a new occurrence
	if q.accept(pendingLookup, store.Item{ID: 2}) {
		t.Fatal("old lookup joined a reopened stack")
	}
	if q.take(pendingPaste) {
		t.Fatal("old paste consumed a new occurrence")
	}
	if got := queueIDs(&q); !slices.Equal(got, []int64{1}) {
		t.Fatalf("reopened queue changed: %v", got)
	}
}

func TestStackQueueDelayedPasteAfterRemoval(t *testing.T) {
	var q stackQueue
	first, second, duplicate := q.reserve(), q.reserve(), q.reserve()
	q.accept(first, store.Item{ID: 1})
	q.accept(second, store.Item{ID: 2})
	q.accept(duplicate, store.Item{ID: 1})
	q.take(first) // the user removed the occurrence being pasted
	if q.take(first) {
		t.Fatal("delayed paste removed the other copy with the same history ID")
	}
	if got := queueIDs(&q); !slices.Equal(got, []int64{2, 1}) {
		t.Fatalf("another occurrence was lost: %v", got)
	}
	if !q.take(second) || q.take(second) {
		t.Fatal("one occurrence must be consumed exactly once")
	}
	if got := queueIDs(&q); !slices.Equal(got, []int64{1}) {
		t.Fatalf("repeated callback consumed another item: %v", got)
	}
}

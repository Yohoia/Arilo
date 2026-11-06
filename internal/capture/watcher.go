package capture

import (
	"sync"
	"sync/atomic"
	"time"

	"arilo/internal/macos"
)

// Copy is one change of the general pasteboard.
type Copy struct {
	Items  []macos.Item
	App    macos.App // the frontmost app when the change was seen
	HasApp bool
	At     time.Time
}

// Watcher polls the general pasteboard's change count, as macOS offers no
// notification of a copy, and reads each change once.
type Watcher struct {
	Interval time.Duration // 300 ms when zero
	OnCopy   func(Copy)    // runs on the watcher's goroutine

	last atomic.Int64
	stop chan struct{}
	once sync.Once
}

// Start begins watching from the pasteboard's current content, which is
// not reported: it was copied before Arilo ran.
func (w *Watcher) Start() {
	w.last.Store(int64(macos.ChangeCount()))
	w.stop = make(chan struct{})
	interval := w.Interval
	if interval == 0 {
		interval = 300 * time.Millisecond
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
				w.poll()
			}
		}
	}()
}

// Stop ends watching.
func (w *Watcher) Stop() {
	w.once.Do(func() {
		if w.stop != nil {
			close(w.stop)
		}
	})
}

// Seen marks a change count as read, as Arilo's own writes are.
func (w *Watcher) Seen(count int) {
	for {
		old := w.last.Load()
		if int64(count) <= old || w.last.CompareAndSwap(old, int64(count)) {
			return
		}
	}
}

func (w *Watcher) poll() {
	n := int64(macos.ChangeCount())
	if n == w.last.Load() {
		return
	}
	app, ok := macos.FrontmostApp()
	items, count := macos.Read()
	old := w.last.Swap(int64(count))
	if int64(count) <= old {
		return // Seen got there first: our own write
	}
	if w.OnCopy != nil {
		w.OnCopy(Copy{Items: items, App: app, HasApp: ok, At: time.Now()})
	}
}

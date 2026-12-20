package app

import (
	"sync"

	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
)

// touchTracker maps native touch pointers (UITouch* on iOS) to stable touch.Sequence
// slots without ever panicking when system gestures or background transitions drop
// touchesEnded / touchesCancelled callbacks.
type touchTracker struct {
	mu    sync.Mutex
	slots [11]uintptr
}

func (t *touchTracker) assign(ptr uintptr, typ touch.Type) (touch.Sequence, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	id := -1
	for i, val := range t.slots {
		if val == ptr {
			id = i
			break
		}
	}
	if id == -1 {
		if typ != touch.TypeBegin {
			return 0, false // An orphan move/end/cancel cannot allocate a new finger.
		}
		for i, val := range t.slots {
			if val == 0 {
				t.slots[i] = ptr
				id = i
				break
			}
		}
		if id == -1 {
			return 0, false // All slots full; drop gracefully instead of panicking.
		}
	}

	if typ == touch.TypeEnd || typ == touch.TypeCancel {
		// UITouch identifies one finger for its complete lifetime. Releasing
		// it must not invalidate the IDs of fingers that are still touching.
		t.slots[id] = 0
	}
	return touch.Sequence(id), true
}

func (t *touchTracker) cancelAll() []touch.Sequence {
	t.mu.Lock()
	defer t.mu.Unlock()

	var cancelled []touch.Sequence
	for i, val := range t.slots {
		if val != 0 {
			t.slots[i] = 0
			cancelled = append(cancelled, touch.Sequence(i))
		}
	}
	return cancelled
}

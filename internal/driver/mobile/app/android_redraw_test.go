package app

import (
	"testing"
	"time"
)

func TestWaitRedrawDone_Frame(t *testing.T) {
	done := make(chan struct{})
	go func() {
		done <- struct{}{}
	}()

	if !waitRedrawDone(done, 5*time.Second) {
		t.Fatal("a published frame was not reported")
	}
}

// Without a frame (the driver skipped publishing) the Android UI thread must be let go
// well before the 5 s ANR limit.
func TestWaitRedrawDone_NoFrame(t *testing.T) {
	done := make(chan struct{})
	start := time.Now()

	if waitRedrawDone(done, 20*time.Millisecond) {
		t.Fatal("reported a frame that never came")
	}
	if waited := time.Since(start); waited > 2*time.Second {
		t.Fatalf("waited %v for a frame that never came", waited)
	}
	if redrawTimeout >= 5*time.Second {
		t.Fatalf("redrawTimeout %v does not keep the UI thread clear of an ANR", redrawTimeout)
	}
}

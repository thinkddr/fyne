package app

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestFileCallbackSlot_TakeOnce(t *testing.T) {
	var s fileCallbackSlot
	if s.take() != nil {
		t.Fatal("an empty slot gave a callback")
	}

	called := 0
	s.set(func(string, func()) { called++ })
	cb := s.take()
	if cb == nil {
		t.Fatal("the callback was not given")
	}
	cb("", nil)
	if called != 1 {
		t.Fatalf("callback ran %d times, want 1", called)
	}
	if s.take() != nil {
		t.Fatal("a callback was given twice")
	}
}

func TestFileCallbackSlot_SetReplaces(t *testing.T) {
	var s fileCallbackSlot
	got := ""
	s.set(func(string, func()) { got = "first" })
	s.set(func(string, func()) { got = "second" })
	s.take()("", nil)
	if got != "second" {
		t.Fatalf("ran the %s callback, want the second", got)
	}
}

// The picker is shown from a goroutine and its result comes on the UI thread: every
// callback set must run at most once, whatever the interleaving. Run with -race.
func TestFileCallbackSlot_Concurrent(t *testing.T) {
	var s fileCallbackSlot
	const n = 200
	var runs [n]atomic.Int32

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < n; i++ {
			s.set(func(string, func()) { runs[i].Add(1) })
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < n; i++ {
			if cb := s.take(); cb != nil {
				cb("", nil)
			}
		}
	}()
	wg.Wait()
	if cb := s.take(); cb != nil {
		cb("", nil)
	}

	for i := range runs {
		if c := runs[i].Load(); c > 1 {
			t.Fatalf("callback %d ran %d times", i, c)
		}
	}
}

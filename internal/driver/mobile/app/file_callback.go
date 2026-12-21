package app

import "sync"

// This file builds on every platform so that the logic is tested on the desktop.

// fileCallbackSlot holds the callback of the file picker being shown. It is set on
// the goroutine that shows the picker and taken on the platform UI thread that
// reports the result.
type fileCallbackSlot struct {
	mu sync.Mutex
	cb func(string, func())
}

// set replaces the waiting callback.
func (s *fileCallbackSlot) set(cb func(string, func())) {
	s.mu.Lock()
	s.cb = cb
	s.mu.Unlock()
}

// take returns the waiting callback, or nil, and clears it so that a result is
// delivered once.
func (s *fileCallbackSlot) take() func(string, func()) {
	s.mu.Lock()
	cb := s.cb
	s.cb = nil
	s.mu.Unlock()
	return cb
}

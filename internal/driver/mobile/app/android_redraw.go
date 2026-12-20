package app

import "time"

// This file builds on every platform so that the logic is tested on the desktop.

// redrawTimeout bounds how long onNativeWindowRedrawNeeded holds the Android UI thread
// waiting for a frame. A frame normally comes within a few vsyncs; Android reports an
// ANR once the UI thread has been blocked for 5 seconds.
const redrawTimeout = 600 * time.Millisecond

// waitRedrawDone waits for a frame to be signalled on done for at most timeout and
// reports whether it was. The sender must not block on done (see mainUI), so a frame
// that comes after the timeout is dropped rather than held for the next wait.
func waitRedrawDone(done <-chan struct{}, timeout time.Duration) bool {
	t := time.NewTimer(timeout)
	defer t.Stop()

	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}

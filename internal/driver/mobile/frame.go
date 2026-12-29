package mobile

import (
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2/internal/driver/mobile/app"
)

// The loop paints at most once per frameInterval while something changes and sleeps
// until the next event otherwise. idleWakeInterval bounds that sleep so that the
// housekeeping that runs with each frame (texture and cache expiry) still happens on an
// idle window.
//
// While something touches the screen, frames may follow each other twice as fast: a line
// that a pen draws or a list that a finger drags trails half as far behind on a 120 Hz
// screen. On a slower one the driver of the screen paces them, because each frame waits
// for the previous one to be shown.
const (
	frameInterval      = time.Second / 60
	touchFrameInterval = time.Second / 120
	idleWakeInterval   = time.Second
)

// frameClock tells the main loop when to ask for the next frame. It replaces a 60 Hz
// ticker that woke an idle app 60 times a second to look for changes, which on a phone
// keeps the processor out of its low power states for as long as the app is on screen.
type frameClock struct {
	timer   *time.Timer
	due     time.Time // earliest time of the next frame
	running bool      // the window is visible

	// touching is that a pen or a finger is on the screen.
	touching bool

	// sleeping is set while the loop waits, so that a goroutine that marks the canvas
	// dirty only sends to woken when there is a loop to wake.
	sleeping atomic.Bool
	woken    chan struct{}
}

func (f *frameClock) init() {
	f.timer = time.NewTimer(idleWakeInterval)
	f.timer.Stop()
	f.woken = make(chan struct{}, 1)
}

// stop ends the frames until running is set again.
func (f *frameClock) stop() {
	f.running = false
	if f.timer != nil {
		f.timer.Stop()
	}
}

// sent notes that a frame was requested at the given time. The next one is one interval
// after the time at which this one was due, not after the time at which the loop got to
// it, so that the small delays of each frame do not add up to a lower frame rate.
func (f *frameClock) sent(now time.Time) {
	interval := f.interval()
	f.due = f.due.Add(interval)
	if f.due.Before(now) || f.due.Sub(now) > interval {
		f.due = now.Add(interval)
	}
}

// interval is the shortest time between two frames.
func (f *frameClock) interval() time.Duration {
	if f.touching {
		return touchFrameInterval
	}
	return frameInterval
}

// wake interrupts the wait of the loop. Safe to call from any goroutine and cheap when
// the loop is awake.
func (f *frameClock) wake() {
	if !f.sleeping.Load() {
		return
	}
	select {
	case f.woken <- struct{}{}:
	default:
	}
}

func (f *frameClock) awake() {
	f.sleeping.Store(false)
}

// scheduleFrame arms the frame clock for the next time that the loop has to paint or to
// look after an idle window.
func (d *driver) scheduleFrame() {
	// Before looking for work: with the setter of the work marking it before it reads
	// sleeping, one of the two always sees the other and no change waits for the idle
	// timeout.
	d.frames.sleeping.Store(true)
	if !d.frames.running {
		return
	}
	d.frames.timer.Reset(d.nextFrame(time.Now()))
}

// nextFrame is how long the loop may wait for events before it has to paint: until the
// next frame slot while something changes, a long idle wait otherwise.
func (d *driver) nextFrame(now time.Time) time.Duration {
	if d.painting { // the last frame is still in the event queue and will come back
		return idleWakeInterval
	}

	nextSlot := max(0, d.frames.due.Sub(now))
	if d.needsFrame() {
		return nextSlot
	}
	if next, running := d.animation.NextTick(); running {
		// An animation that holds still says until when, like a blinking cursor.
		return max(nextSlot, min(next.Sub(now), idleWakeInterval))
	}
	return idleWakeInterval
}

// needsFrame reports whether the current window has something to paint: a dirty canvas,
// or a painter that has to be set up for a new graphics context.
func (d *driver) needsFrame() bool {
	w := d.currentWindow()
	if w == nil {
		return false
	}
	c, ok := w.Canvas().(*canvas)
	if !ok {
		return false
	}
	return c.IsDirty() || d.glGeneration != app.GLContextGeneration() ||
		(d.glctx != nil && (!c.initialized || !c.Painter().IsInitialized()))
}

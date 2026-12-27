package mobile

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
)

func newFrameTestDriver() (*driver, *canvas) {
	d := NewGoMobileDriver().(*driver)
	d.frames.init()
	d.frames.running = true
	d.glGeneration = app.GLContextGeneration()
	w := d.CreateWindow("main").(*window)
	w.visible = true
	c := w.Canvas().(*canvas)
	c.CheckDirtyAndClear()
	return d, c
}

func TestDriver_NextFrame(t *testing.T) {
	d, c := newFrameTestDriver()
	now := time.Now()
	d.frames.due = now.Add(5 * time.Millisecond)

	assert.Equal(t, idleWakeInterval, d.nextFrame(now), "with nothing to paint the loop sleeps until the next event")

	c.SetDirty()
	assert.Equal(t, 5*time.Millisecond, d.nextFrame(now), "a dirty canvas is painted at the next frame slot")
	assert.Zero(t, d.nextFrame(now.Add(time.Second)), "an overdue frame is painted without waiting")

	d.painting = true
	assert.Equal(t, idleWakeInterval, d.nextFrame(now), "a second frame was asked for while one is in the queue")
	d.painting = false

	c.CheckDirtyAndClear()
	d.glGeneration++
	assert.Equal(t, 5*time.Millisecond, d.nextFrame(now), "a lost graphics context has to be set up again at once")
}

func TestDriver_NextFrameWithAnimation(t *testing.T) {
	d, _ := newFrameTestDriver()
	const still = 200 * time.Millisecond

	blink := fyne.NewAnimation(time.Hour, func(float32) { d.HoldAnimation(still) })
	d.StartAnimation(blink)
	assert.Zero(t, d.nextFrame(time.Now()), "an animation that has just started is ticked at once")
	d.animation.TickAnimations()
	next := d.nextFrame(time.Now())
	assert.Greater(t, next, still/2, "awake while the animation holds still")
	assert.LessOrEqual(t, next, still)

	d.StartAnimation(fyne.NewAnimation(time.Hour, func(float32) {}))
	d.animation.TickAnimations()
	now := time.Now()
	d.frames.sent(now)
	assert.LessOrEqual(t, d.nextFrame(now), frameInterval, "an animation that moves is ticked on each frame")
}

func TestFrameClock_KeepsTheRate(t *testing.T) {
	f := &frameClock{}
	start := time.Now()
	f.sent(start)
	assert.Equal(t, start.Add(frameInterval), f.due)

	// Each frame goes out a bit late: the next one is still due on the beat.
	for i := 1; i <= 10; i++ {
		f.sent(f.due.Add(2 * time.Millisecond))
		assert.Equal(t, start.Add(time.Duration(i+1)*frameInterval), f.due)
	}

	// After a pause there is no burst to catch up.
	late := f.due.Add(time.Second)
	f.sent(late)
	assert.Equal(t, late.Add(frameInterval), f.due)

	// A frame that goes out at once, ahead of the beat, moves the beat.
	f.due = late.Add(frameInterval)
	early := late.Add(frameInterval / 4)
	f.sent(early)
	assert.Equal(t, early.Add(frameInterval), f.due)
}

func TestFrameClock_WakesOnlyASleepingLoop(t *testing.T) {
	d, c := newFrameTestDriver()

	d.frames.wake()
	assert.Empty(t, d.frames.woken, "an awake loop looks for work before it sleeps")

	d.scheduleFrame()
	for range 3 {
		c.SetDirty()
		d.frames.wake()
	}
	assert.Len(t, d.frames.woken, 1)
	<-d.frames.woken
	d.frames.awake()

	d.scheduleFrame()
	select {
	case <-d.frames.timer.C:
	case <-time.After(idleWakeInterval / 2):
		t.Error("the dirty canvas did not get its frame")
	}
}

func TestFrameClock_StoppedWhileNotVisible(t *testing.T) {
	d, c := newFrameTestDriver()
	c.SetDirty()
	d.scheduleFrame()
	d.frames.stop()
	d.scheduleFrame()
	select {
	case <-d.frames.timer.C:
		t.Error("asked for a frame while the window is not visible")
	case <-time.After(4 * frameInterval):
	}
}

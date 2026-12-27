package animation

import (
	"time"

	"fyne.io/fyne/v2"
)

type anim struct {
	a            *fyne.Animation
	repeatsLeft  int
	reverse      bool
	start        time.Time
	lastDuration time.Duration
	pinTime      time.Time
	pinProgress  float32
	stopped      bool
	idleUntil    time.Time // no tick before this, see SkipFor
}

func newAnim(a *fyne.Animation) *anim {
	now := time.Now()
	animate := &anim{
		a:            a,
		start:        now,
		lastDuration: a.Duration,
		pinTime:      now,
	}
	animate.repeatsLeft = a.RepeatCount
	return animate
}

func (a *anim) progressFraction(now time.Time, duration time.Duration) float32 {
	remaining := a.start.Add(duration).Sub(a.pinTime)
	if remaining <= 0 {
		return 1
	}
	val := a.pinProgress + (1-a.pinProgress)*float32(now.Sub(a.pinTime))/float32(remaining)
	if val > 1 {
		return 1
	}
	if val < 0 {
		return 0
	}
	return val
}

func (a *anim) resetCycle(now time.Time) {
	a.start = now
	a.pinTime = now
	a.pinProgress = 0
	a.lastDuration = a.a.Duration
}

func (a *anim) setStopped() {
	a.stopped = true
}

func (a *anim) isStopped() bool {
	return a.stopped
}

// readSkip takes the skip that the Tick callback just asked for, if any.
func (a *anim) readSkip() {
	d := time.Duration(skipFor.Swap(0))
	if d <= 0 {
		a.idleUntil = time.Time{}
		return
	}
	a.idleUntil = time.Now().Add(d)
}

func (a *anim) isIdle() bool {
	return !a.idleUntil.IsZero() && time.Now().Before(a.idleUntil)
}

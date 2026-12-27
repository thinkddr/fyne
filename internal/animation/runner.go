package animation

import (
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
)

// skipFor carries what [SkipFor] was told from a Tick callback to the runner that
// called it. Animations are ticked on the main goroutine, so one value is enough; it
// is atomic because tests tick runners from other goroutines.
var skipFor atomic.Int64

// SkipFor is called from inside the Tick callback of an animation to say that it has
// nothing to change for the duration d: the runner does not tick it again before that,
// and the driver can sleep until then if nothing else moves. It is for animations that
// hold still for most of their time, like the blinking cursor of a text entry, which
// would otherwise wake the app at the frame rate of the monitor to do nothing.
//
// The skip ends no later than the callback says, it is not carried over a Stop, and the
// progress of the animation keeps following the clock meanwhile. It does not reach over
// the end of a cycle: the next one starts when the runner sees the end of this one, so a
// longer skip would only delay it.
func SkipFor(d time.Duration) {
	skipFor.Store(int64(d))
}

// Runner is the main driver for animations package
type Runner struct {
	// animationMutex synchronizes access to `animations` and `pendingAnimations`
	// between the runner goroutine and calls to Start and Stop
	animationMutex sync.RWMutex

	// animations is the list of animations that are being ticked in the current frame
	animations []*anim

	// pendingAnimations is animations that have been started but not yet picked up
	// by the runner goroutine to be ticked each frame
	pendingAnimations []*anim

	// nextFrameAnimations is the list of animations that will be ticked in the next frame.
	// It is accessed only by the runner goroutine and accumulates the continuing animations
	// during a tick that are not completed, plus the pendingAnimations picked up at the end of the frame.
	// At the end of a full frame of animations, the nextFrameAnimations slice is swapped with
	// the current `animations` slice which is then cleared out, while holding the mutex.
	nextFrameAnimations []*anim

	runnerStarted bool
}

// Start will register the passed application and initiate its ticking.
func (r *Runner) Start(a *fyne.Animation) {
	r.animationMutex.Lock()
	defer r.animationMutex.Unlock()

	if !r.runnerStarted {
		r.runnerStarted = true
		if r.animations == nil {
			// initialize with excess capacity to avoid re-allocations
			// on subsequent Starts
			r.animations = make([]*anim, 0, 16)
		}
		r.animations = append(r.animations, newAnim(a))
	} else {
		if r.pendingAnimations == nil {
			// initialize with excess capacity to avoid re-allocations
			// on subsequent Starts
			r.pendingAnimations = make([]*anim, 0, 16)
		}
		r.pendingAnimations = append(r.pendingAnimations, newAnim(a))
	}
}

// Running reports whether any animation is being ticked or waiting to start.
func (r *Runner) Running() bool {
	r.animationMutex.RLock()
	defer r.animationMutex.RUnlock()
	return r.runnerStarted
}

// NextTick reports whether any animation is running and, if so, when the first of them
// has something to do. The drivers use it to keep painting at the frame rate while
// something moves and to sleep until the next event otherwise. The zero time means that
// an animation is due now. It must be called from the goroutine that ticks the runner.
func (r *Runner) NextTick() (next time.Time, running bool) {
	r.animationMutex.RLock()
	defer r.animationMutex.RUnlock()

	if !r.runnerStarted {
		return time.Time{}, false
	}
	if len(r.animations) == 0 || len(r.pendingAnimations) > 0 {
		return time.Time{}, true
	}
	next = r.animations[0].idleUntil
	for _, a := range r.animations[1:] {
		if a.idleUntil.Before(next) {
			next = a.idleUntil
		}
	}
	return next, true
}

// Stop causes an animation to stop ticking (if it was still running) and removes it from the runner.
func (r *Runner) Stop(a *fyne.Animation) {
	r.animationMutex.Lock()
	defer r.animationMutex.Unlock()

	newList := make([]*anim, 0, len(r.animations))
	stopped := false
	for _, item := range r.animations {
		if item.a != a {
			newList = append(newList, item)
		} else {
			item.setStopped()
			stopped = true
		}
	}
	r.animations = newList
	if stopped {
		return
	}

	newList = make([]*anim, 0, len(r.pendingAnimations))
	for _, item := range r.pendingAnimations {
		if item.a != a {
			newList = append(newList, item)
		} else {
			item.setStopped()
		}
	}
	r.pendingAnimations = newList
}

// TickAnimations progresses all running animations by one tick.
// This will be called from the driver to update objects immediately before next paint.
func (r *Runner) TickAnimations() {
	if !r.runnerStarted {
		return
	}

	done := r.runOneFrame()

	if done {
		r.animationMutex.Lock()
		r.runnerStarted = false
		r.animationMutex.Unlock()
	}
}

func (r *Runner) runOneFrame() (done bool) {
	r.animationMutex.Lock()
	oldList := r.animations
	r.animationMutex.Unlock()
	for _, a := range oldList {
		if !a.isStopped() && (a.isIdle() || r.tickAnimation(a)) {
			r.nextFrameAnimations = append(r.nextFrameAnimations, a)
		}
	}

	r.animationMutex.Lock()
	// nil out old r.animations for re-use as next r.nextFrameAnimations
	tmp := r.animations
	clear(tmp)
	r.animations = append(r.nextFrameAnimations, r.pendingAnimations...)
	r.nextFrameAnimations = tmp[:0]
	clear(r.pendingAnimations)
	r.pendingAnimations = r.pendingAnimations[:0]
	done = len(r.animations) == 0
	r.animationMutex.Unlock()
	return done
}

// tickAnimation will process a frame of animation and return true if this should continue animating
func (r *Runner) tickAnimation(a *anim) bool {
	skipFor.Store(0)
	defer a.readSkip()

	duration := a.a.Duration
	now := time.Now()

	if duration != a.lastDuration {
		a.pinProgress = a.progressFraction(now, a.lastDuration)
		a.pinTime = now
		a.lastDuration = duration
	}

	if !now.Before(a.start.Add(duration)) {
		if a.reverse {
			a.a.Tick(0.0)
			if a.repeatsLeft == 0 {
				return false
			}
			a.reverse = false
		} else {
			a.a.Tick(1.0)
			if a.a.AutoReverse {
				a.reverse = true
			}
		}
		if !a.reverse {
			if a.repeatsLeft == 0 {
				return false
			}
			if a.repeatsLeft > 0 {
				a.repeatsLeft--
			}
		}

		a.resetCycle(time.Now())
		return true
	}

	val := a.progressFraction(now, duration)
	curve := a.a.Curve
	if curve == nil {
		curve = fyne.AnimationEaseInOut
	}
	if a.reverse {
		a.a.Tick(curve(1 - val))
	} else {
		a.a.Tick(curve(val))
	}

	return true
}

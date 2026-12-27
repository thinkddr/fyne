package widget

import (
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal/animation"
	col "fyne.io/fyne/v2/internal/color"
	"fyne.io/fyne/v2/theme"
)

var timeNow = time.Now // used in tests

const (
	cursorInterruptDuration = 300 * time.Millisecond
	cursorFadeAlpha         = uint8(0x16)
	cursorFadeRatio         = float32(0.2)

	fadeStart = 0.5 - cursorFadeRatio/2
	fadeStop  = 0.5 + cursorFadeRatio/2

	cursorBlinkDuration = time.Second / 2 // from opaque to dimmed, and the same back
)

type entryCursorAnimation struct {
	cursor            *canvas.Rectangle
	anim              *fyne.Animation
	opaqueColor       color.NRGBA
	lastInterruptTime time.Time
}

func newEntryCursorAnimation(cursor *canvas.Rectangle) *entryCursorAnimation {
	return &entryCursorAnimation{cursor: cursor}
}

// creates fyne animation
//
// Each color change repaints the whole window, for as long as an entry has the focus.
// So the fade, which lasts about 50 ms, is a single step halfway instead of one per
// frame, and between changes the animation tells the runner how long it holds still so
// that the app can sleep.
func (a *entryCursorAnimation) createAnim() *fyne.Animation {
	r, g, b, opaqueAlpha := col.ToNRGBA(theme.Color(theme.ColorNamePrimary))
	a.opaqueColor = color.NRGBA{R: r, G: g, B: b, A: opaqueAlpha}
	endColor := color.NRGBA{R: r, G: g, B: b, A: cursorFadeAlpha}
	fadeColor := color.NRGBA{R: r, G: g, B: b, A: opaqueAlpha/2 + cursorFadeAlpha/2}
	a.cursor.FillColor = a.opaqueColor

	last := float32(0)
	interrupted := false
	anim := fyne.NewAnimation(cursorBlinkDuration, func(f float32) {
		if since := timeNow().Sub(a.lastInterruptTime); since < cursorInterruptDuration {
			interrupted = true
			a.setColor(a.opaqueColor)
			animation.SkipFor(cursorInterruptDuration - since)
			return
		}

		if interrupted {
			interrupted = false
			// stop and start effectively restarts animation from the beginning
			a.anim.Stop()
			a.anim.Start()
			return
		}

		switch {
		case f <= fadeStart:
			a.setColor(a.opaqueColor)
		case f >= fadeStop:
			a.setColor(endColor)
		default:
			a.setColor(fadeColor)
		}
		animation.SkipFor(untilNextCursorColor(last, f))
		last = f
	})

	anim.RepeatCount = fyne.AnimationRepeatForever
	anim.AutoReverse = true
	return anim
}

// setColor paints the cursor in the given color, if it is not already.
func (a *entryCursorAnimation) setColor(c color.NRGBA) {
	if a.cursor.FillColor == c {
		return
	}
	a.cursor.FillColor = c
	a.cursor.Refresh()
}

// untilNextCursorColor returns how long the cursor keeps the color it has when the
// animation goes from the value last to the value f. It never reaches over the end of a
// half cycle (f at 0 or 1), as the runner starts the next one when it sees that end.
func untilNextCursorColor(last, f float32) time.Duration {
	// A half cycle that has just ended: the next one runs in the opposite direction.
	if f >= 1 {
		last, f = 1.1, 1
	} else if f <= 0 {
		last, f = -0.1, 0
	}
	if f < last { // it is symmetric, so look at the way back as if it was the way there
		f = 1 - f
	}

	next := float32(1)
	if f <= fadeStart {
		next = fadeStart
	} else if f < fadeStop {
		next = fadeStop
	}
	return time.Duration((easeInOutInverse(next) - easeInOutInverse(f)) * float64(cursorBlinkDuration))
}

// easeInOutInverse returns the progress in time at which [fyne.AnimationEaseInOut], the
// curve of the cursor animation, has the value f.
func easeInOutInverse(f float32) float64 {
	if f <= 0.5 {
		return math.Sqrt(float64(f) / 2)
	}
	return 1 - math.Sqrt(float64(1-f)/2)
}

// starts cursor animation.
func (a *entryCursorAnimation) start() {
	if a.anim == nil {
		a.anim = a.createAnim()
		a.anim.Start()
	}
}

// Stops the animation for cursorInterruptDuration.
// This is used to keep the cursor visible while typing.
func (a *entryCursorAnimation) interrupt() {
	a.lastInterruptTime = timeNow()
	if a.anim != nil {
		// The animation may be holding still: do not wait for its next tick to show it.
		// It goes through Tick for those that wrap it to give the cursor another color.
		a.anim.Tick(0)
	}
}

func (a *entryCursorAnimation) stop() {
	if a.anim != nil {
		a.anim.Stop()
		a.anim = nil
	}
}

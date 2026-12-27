package widget

import (
	"image/color"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal/animation"
	col "fyne.io/fyne/v2/internal/color"
	_ "fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestEntryCursorAnim(t *testing.T) {
	cursorOpaque := theme.Color(theme.ColorNamePrimary)
	r, g, b, _ := col.ToNRGBA(cursorOpaque)
	cursorDim := color.NRGBA{R: r, G: g, B: b, A: 0x16}

	alpha := func(c color.Color) uint8 {
		_, _, _, a := col.ToNRGBA(c)
		return a
	}

	cursor := canvas.NewRectangle(color.Black)
	a := newEntryCursorAnimation(cursor)
	a.start()

	assert.True(t, a.anim.AutoReverse)
	assert.Equal(t, fyne.AnimationRepeatForever, a.anim.RepeatCount)

	t.Run("animation changes from opaque to dimmed fading only a small time in between", func(t *testing.T) {
		a.anim.Tick(0.0)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(0.4)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(0.5)
		assert.InDelta(t, (alpha(cursorOpaque)-alpha(cursorDim))/2+alpha(cursorDim), alpha(a.cursor.FillColor), 1)
		a.anim.Tick(0.6)
		assert.Equal(t, alpha(cursorDim), alpha(a.cursor.FillColor))
		a.anim.Tick(1.0)
		assert.Equal(t, alpha(cursorDim), alpha(a.cursor.FillColor))
	})

	t.Run("interrupted animation is always opaque", func(t *testing.T) {
		a.interrupt()
		a.anim.Tick(0.0)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(0.5)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(1.0)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
	})

	t.Run("animation starts fading out again 300ms after interruption", func(t *testing.T) {
		timeNow = func() time.Time {
			return time.Now().Add(300 * time.Millisecond)
		}
		a.anim.Tick(0.0)
		a.anim.Tick(0.0) // first tick after interruption period creates a new animation which is ticked by the test driver to 1.0 directly
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(0.4)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(0.5)
		assert.InDelta(t, (alpha(cursorOpaque)-alpha(cursorDim))/2+alpha(cursorDim), alpha(a.cursor.FillColor), 1)
		a.anim.Tick(0.6)
		assert.Equal(t, alpha(cursorDim), alpha(a.cursor.FillColor))
		a.anim.Tick(1.0)
		assert.Equal(t, alpha(cursorDim), alpha(a.cursor.FillColor))
	})

	t.Run("subsequent interruption works", func(t *testing.T) {
		timeNow = time.Now
		a.interrupt()
		a.anim.Tick(0.0)
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))

		timeNow = func() time.Time {
			return time.Now().Add(300 * time.Millisecond)
		}
		a.anim.Tick(0.0)
		a.anim.Tick(0.0) // first tick after interruption period creates a new animation which is ticked by the test driver to 1.0 directly
		assert.Equal(t, alpha(cursorOpaque), alpha(a.cursor.FillColor))
		a.anim.Tick(1.0)
		assert.Equal(t, alpha(cursorDim), alpha(a.cursor.FillColor))
	})

	a.stop()
	assert.Nil(t, a.anim)
}

// TestEntryCursorAnimHoldsStill runs the cursor in the real animation runner for two
// blinks: it may only be ticked when its color changes, or the app would be awake at the
// frame rate of the monitor for as long as an entry has the focus.
func TestEntryCursorAnimHoldsStill(t *testing.T) {
	cursor := canvas.NewRectangle(color.Black)
	a := newEntryCursorAnimation(cursor)
	a.anim = a.createAnim()

	ticks, changes := 0, 0
	tick := a.anim.Tick
	a.anim.Tick = func(f float32) {
		before := cursor.FillColor
		tick(f)
		ticks++
		if cursor.FillColor != before {
			changes++
		}
	}

	run := &animation.Runner{}
	run.Start(a.anim)
	const blinks = 2
	end := time.Now().Add(blinks * 2 * cursorBlinkDuration)
	wakes := 0
	for time.Now().Before(end) {
		run.TickAnimations()
		wakes++
		next, running := run.NextTick()
		require.True(t, running)
		time.Sleep(max(time.Until(next), time.Millisecond))
	}

	// Two color changes for each half blink. A slow machine may miss the 50 ms step in
	// between, so only a cursor that does not blink at all is an error at the low end.
	assert.GreaterOrEqual(t, changes, blinks*2-1)
	assert.LessOrEqual(t, changes, blinks*4)
	assert.LessOrEqual(t, ticks, blinks*2*5, "ticked while nothing changes")
	assert.LessOrEqual(t, wakes, blinks*2*5, "awake while nothing changes")
}

func TestEntryCursorAnimUntilNextColor(t *testing.T) {
	half := cursorBlinkDuration.Seconds()
	start, stop := easeInOutInverse(fadeStart)*half, easeInOutInverse(fadeStop)*half

	for name, tt := range map[string]struct {
		last, f float32
		want    float64
	}{
		"start of the blink":                 {0, 0, start},
		"opaque on the way to dimmed":        {0, 0.08, start - 0.2*half},
		"fading out":                         {0.4, 0.5, stop - 0.5*half},
		"dimmed until the end of the half":   {0.5, 0.6, half - stop},
		"start of the way back":              {0.9, 1, start},
		"dimmed on the way back":             {1, 0.92, start - 0.2*half},
		"fading in":                          {0.6, 0.5, stop - 0.5*half},
		"opaque again until the end of it":   {0.5, 0.4, half - stop},
		"a missed end still changes in time": {1, 0, start},
	} {
		t.Run(name, func(t *testing.T) {
			assert.InDelta(t, tt.want, untilNextCursorColor(tt.last, tt.f).Seconds(), 0.001)
		})
	}
}

func TestEntryCursorAnimInterruptShowsAtOnce(t *testing.T) {
	a := newEntryCursorAnimation(canvas.NewRectangle(color.Black))
	a.start()
	defer a.stop()
	timeNow = func() time.Time { return time.Now().Add(time.Hour) }
	defer func() { timeNow = time.Now }()

	a.anim.Tick(1)
	require.NotEqual(t, a.opaqueColor, a.cursor.FillColor)
	a.interrupt()
	assert.Equal(t, a.opaqueColor, a.cursor.FillColor, "a key press must not wait for the next change of the cursor")

	// An app may wrap Tick to give the cursor a color of its own.
	own := color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}
	tick := a.anim.Tick
	a.anim.Tick = func(f float32) {
		tick(f)
		a.cursor.FillColor = own
	}
	a.interrupt()
	assert.Equal(t, own, a.cursor.FillColor)
}

package mobile

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	fynecanvas "fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	intapp "fyne.io/fyne/v2/internal/app"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/driver/mobile/event/lifecycle"
	"fyne.io/fyne/v2/widget"
)

func Test_mobileDriver_AbsolutePositionForObject(t *testing.T) {
	for name, tt := range map[string]struct {
		want          fyne.Position
		windowIsChild bool
		windowPadded  bool
	}{
		"for an unpadded primary (non-child) window it is (0,0)": {
			want:          fyne.NewPos(0, 0),
			windowIsChild: false,
			windowPadded:  false,
		},
		"for a padded primary (non-child) window it is (padding,padding)": {
			want:          fyne.NewPos(4, 4),
			windowIsChild: false,
			windowPadded:  true,
		},
		"for an unpadded child window it is (0,0)": {
			want:          fyne.NewPos(0, 0),
			windowIsChild: true,
			windowPadded:  false,
		},
		"for a padded child window it is (padding,padding)": {
			want:          fyne.NewPos(4, 4),
			windowIsChild: true,
			windowPadded:  true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var o fyne.CanvasObject
			size := fyne.NewSize(100, 100)
			d := &driver{}
			w := d.CreateWindow("main")
			w.SetPadded(tt.windowPadded)
			l := widget.NewLabel("main window")
			if !tt.windowIsChild {
				o = l
			}
			w.SetContent(l)
			w.Show()
			w.Resize(size)
			w = d.CreateWindow("child1")
			w.SetContent(widget.NewLabel("first child"))
			if tt.windowIsChild {
				w.Show()
			}
			w.Resize(size)
			w = d.CreateWindow("child2 - hidden")
			w.SetContent(widget.NewLabel("second child"))
			w.Resize(size)
			w = d.CreateWindow("child3")
			r := fynecanvas.NewRectangle(color.White)
			r.SetMinSize(fyne.NewSize(42, 17))
			w.SetPadded(tt.windowPadded)
			w.SetContent(container.NewVBox(r))
			if tt.windowIsChild {
				w.Show()
				o = r
			}
			w.Resize(size)
			w = d.CreateWindow("child4 - hidden")
			w.SetContent(widget.NewLabel("fourth child"))
			w.Resize(size)

			got := d.AbsolutePositionForObject(o)
			assert.Equal(t, tt.want, got)
		})
	}
}

// A fyne.Do issued before the event loop starts is queued, not run on the caller: run
// there, it raced the main thread (Sytue CertiPDF crashed in the text shaper on iOS).
func TestDoFromGoroutineBeforeRunIsQueued(t *testing.T) {
	d := NewGoMobileDriver().(*driver)
	ran := false
	d.DoFromGoroutine(func() { ran = true }, false)
	if ran {
		t.Fatal("fn ran on the calling goroutine before the loop started")
	}
	(<-d.queuedFuncs.Out())()
	if !ran {
		t.Fatal("the queued fn did not run")
	}
}

// Resigning active before the first handlePaint initialized the GL painter
// (e.g. Face ID / system alert at launch) must not dereference a nil GL context.
func TestHandleLifecycle_ResignActiveBeforeInitDoesNotPanic(t *testing.T) {
	d := NewGoMobileDriver().(*driver)
	w := d.CreateWindow("main").(*window)
	c := w.Canvas().(*canvas)
	c.initialized = false

	// Install a minimal current app with a real internal Lifecycle so handleLifecycle runs.
	prev := fyne.CurrentApp()
	defer fyne.SetCurrentApp(prev)
	exited := false
	lc := &intapp.Lifecycle{}
	lc.SetOnExitedForeground(func() { exited = true })
	fyne.SetCurrentApp(&lifecycleStubApp{App: prev, lc: lc})

	assert.NotPanics(t, func() {
		d.handleLifecycle(lifecycle.Event{
			From: lifecycle.StageFocused,
			To:   lifecycle.StageVisible,
		}, w)
	})
	assert.True(t, exited)
}

func TestSyncGLContext_ResetsCanvasAndDropsTextures(t *testing.T) {
	d := NewGoMobileDriver().(*driver)
	w := d.CreateWindow("main").(*window)
	c := w.Canvas().(*canvas)
	c.initialized = true
	d.glGeneration = 99 // differs from app.GLContextGeneration() (0)

	freed := false
	ent := cache.FontCacheEntry{Canvas: c}
	ent.Text = "stale-after-disconnect"
	cache.SetTextTexture(ent, cache.NoTexture, c, func() { freed = true })

	d.syncGLContext()

	assert.False(t, c.initialized)
	assert.False(t, freed, "syncGLContext must drop textures without invoking GL DeleteTexture")
	_, ok := cache.GetTextTexture(ent)
	assert.False(t, ok)
}

// A text is cached by its size in the layout: after a phone unfolds to a screen with
// another density, the texture of the first one would be the wrong size.
func TestSetScale_FreesTheTexturesOfTheOtherScale(t *testing.T) {
	d := NewGoMobileDriver().(*driver)
	w := d.CreateWindow("main").(*window)
	c := w.Canvas().(*canvas)
	c.rescaled = false
	c.CheckDirtyAndClear()

	freed := 0
	ent := cache.FontCacheEntry{Canvas: c}
	ent.Text = "folded"
	cache.SetTextTexture(ent, cache.NoTexture, c, func() { freed++ })

	c.setScale(c.scale)
	c.freeRescaledTextures()
	assert.Zero(t, freed, "the same scale keeps them")
	assert.False(t, c.IsDirty())

	c.setScale(c.scale * 1.25)
	c.freeRescaledTextures()
	assert.Equal(t, 1, freed)
	assert.True(t, c.IsDirty())
	_, ok := cache.GetTextTexture(ent)
	assert.False(t, ok)

	c.freeRescaledTextures()
	assert.Equal(t, 1, freed, "only once")
}

type lifecycleStubApp struct {
	fyne.App
	lc fyne.Lifecycle
}

func (a *lifecycleStubApp) Lifecycle() fyne.Lifecycle { return a.lc }

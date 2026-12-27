package glfw

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/app"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/driver/common"
	"fyne.io/fyne/v2/internal/painter"
	"fyne.io/fyne/v2/internal/scale"
)

type funcData struct {
	f    func()
	done chan struct{} // Zero allocation signalling channel
}

// channel for queuing functions on the main thread
var (
	funcQueue        = async.NewUnboundedChan[funcData]()
	running, drained atomic.Bool
	// queueStopped is closed by shutdown when it sets drained: the functions still
	// in funcQueue will not run, so the callers waiting for one return.
	queueStopped = make(chan struct{})
	// queueLock is held for reading to send to funcQueue or to wake the main loop,
	// and for writing by shutdown to set drained and terminate GLFW: nothing is
	// sent after drained is set and no wake-up reaches a terminated GLFW.
	queueLock sync.RWMutex

	// queuedFuncs counts the functions sent to funcQueue that the main loop has not
	// picked up yet. funcQueue forwards through a goroutine, so its Out channel can
	// still be empty right after a send: the counter is what tells the loop not to
	// go to sleep with work on its way.
	queuedFuncs atomic.Int64
	// sleeping is set while the main loop waits for events, so that the code that
	// gives it work only posts a wake-up event when one is needed.
	sleeping atomic.Bool
)

// The loop paints at most once per frameInterval while something changes and sleeps
// until the next event otherwise. idleWakeInterval bounds that sleep so that
// housekeeping that runs with each frame (texture and cache expiry) still happens
// on an idle window.
const (
	defaultFrameInterval = time.Second / 60
	minFrameInterval     = time.Second / 240
	idleWakeInterval     = time.Second
)

// wakeMainLoop interrupts the main loop if it is waiting for events. Safe to call
// from any goroutine; cheap when the loop is awake.
func wakeMainLoop() {
	if !sleeping.Load() {
		return
	}

	queueLock.RLock()
	defer queueLock.RUnlock()
	if !drained.Load() {
		postEmptyEvent()
	}
}

// Arrange that main.main runs on main thread.
func init() {
	runtime.LockOSThread()
	async.SetMainGoroutine()
}

// force a function f to run on the main thread
func runOnMain(f func()) {
	runOnMainWithWait(f, true)
}

// force a function f to run on the main thread and specify if we should wait for it to return
func runOnMainWithWait(f func(), wait bool) {
	// If we are on main before app run just execute - otherwise add it to the main queue and wait.
	if !running.Load() && async.IsMainGoroutine() {
		f()
		return
	}

	if !wait {
		if !queueOnMain(funcData{f: f}) {
			f()
		}
		return
	}

	done := common.DonePool.Get()
	defer common.DonePool.Put(done)
	if !queueOnMain(funcData{f: f, done: done}) {
		f()
		return
	}
	select {
	case <-done:
	case <-queueStopped: // the app shut down before f could run
	}
}

// queueOnMain sends a function to the main loop and wakes it up. It returns false
// without sending once the app is shutting down, as the queue is stopped: the
// caller then needs to run the function as-is.
func queueOnMain(fn funcData) bool {
	queueLock.RLock()
	defer queueLock.RUnlock()
	if drained.Load() {
		return false
	}

	// Count the function BEFORE sending it and check `sleeping` after: with the loop
	// setting `sleeping` before reading the counter, one of the two always sees the
	// other and no function waits for the idle timeout.
	queuedFuncs.Add(1)
	funcQueue.In() <- fn
	if sleeping.Load() {
		postEmptyEvent()
	}
	return true
}

func decideRepaint(visible, ready bool, checkDirtyAndClear func() bool) bool {
	return visible && ready && checkDirtyAndClear()
}

func (d *gLDriver) drawSingleFrame() {
	refreshed := false
	for _, win := range d.windowList() {
		w := win.(*window)
		if w.closing {
			continue
		}

		if decideRepaint(w.visible, w.frame.ready(), w.canvas.CheckDirtyAndClear) {
			w.RunWithContext(func() {
				if w.driver.repaintWindow(w) {
					refreshed = true
				}
			})
			w.updateAccessibility()
		} else {
			w.markCacheAlive()
		}
	}
	cache.Clean(refreshed)
}

func (w *window) markCacheAlive() {
	threshold := time.Now().Add(10*time.Second - cache.ValidDuration)
	if w.lastWalkedTime.Before(threshold) {
		w.canvas.WalkTrees(nil, func(node *common.RenderCacheNode, _ fyne.Position) {
			_ = cache.GetCanvasForObject(node.Obj())
			if wid, ok := node.Obj().(fyne.Widget); ok {
				_, _ = cache.CachedRenderer(wid)
			}
		})
		w.lastWalkedTime = time.Now()
	}
}

func (d *gLDriver) applyThemeToWindow(w fyne.Window) {
	if win, ok := w.(*window); ok {
		win.setDarkMode()
	}
}

func (d *gLDriver) runGL() {
	if !running.CompareAndSwap(false, true) {
		return // Run was called twice.
	}

	d.init()
	if d.trayStart != nil {
		d.trayStart()
	}

	fyne.CurrentApp().Settings().AddListener(func(set fyne.Settings) {
		painter.ClearFontCache()
		cache.ResetThemeCaches()
		app.ApplySettingsWithCallback(set, fyne.CurrentApp(), func(w fyne.Window) {
			d.applyThemeToWindow(w)
			c, ok := w.Canvas().(*glCanvas)
			if !ok {
				return
			}
			c.applyThemeOutOfTreeObjects()
			c.reloadScale()
		})
	})

	if f := fyne.CurrentApp().Lifecycle().(*app.Lifecycle).OnStarted(); f != nil {
		f()
	}

	// Event driven: wait for input (or work sent with fyne.Do, a refresh or an
	// animation) and paint right away if the last frame is at least one frame
	// interval old. A fixed 60 Hz ticker made every key press and every network
	// result wait for the next tick, 8 ms on average and up to 17 ms, and woke the
	// process 60 times a second while nothing happened.
	common.WakeHook = wakeMainLoop
	defer func() { common.WakeHook = nil }()
	frameInterval := d.frameInterval()
	var lastFrame time.Time
	for {
		if d.runQueuedFuncs() {
			d.shutdown()
			return
		}

		d.waitForEvents(d.nextWake(lastFrame, frameInterval))

		if d.runQueuedFuncs() {
			d.shutdown()
			return
		}

		now := time.Now()
		if now.Sub(lastFrame) < frameInterval {
			continue
		}
		lastFrame = now

		for i := 0; i < len(d.windows); i++ {
			w := d.windows[i].(*window)
			w.ensurePositionProcessed()

			if w.viewport == nil {
				continue
			}

			if w.viewport.ShouldClose() {
				d.destroyWindow(w, i)
				i-- // Trailing windows are moved forward one step.
				continue
			}

			expand := w.shouldExpand
			fullScreen := w.fullScreen

			if expand && !fullScreen {
				w.fitContent()
				shouldExpand := w.shouldExpand
				w.shouldExpand = false
				view := w.viewport

				if shouldExpand && runtime.GOOS != "js" {
					view.SetSize(w.shouldWidth, w.shouldHeight)
				}
			}
		}

		d.animation.TickAnimations()
		d.drawSingleFrame()
	}
}

// runQueuedFuncs runs the functions queued for the main thread and reports whether
// the driver is shutting down.
func (d *gLDriver) runQueuedFuncs() (quit bool) {
	for queuedFuncs.Load() > 0 {
		select {
		case <-d.done:
			return true
		case f := <-funcQueue.Out():
			queuedFuncs.Add(-1)
			f.f()
			if f.done != nil {
				f.done <- struct{}{}
			}
		}
	}

	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

func (d *gLDriver) shutdown() {
	// Stop the queue while no function is being sent to it: the callers waiting for
	// a queued function are released and later callers run their function as-is,
	// once GLFW is terminated. funcQueue is not closed, as its goroutine would then
	// spin to deliver what it holds to a loop that no longer reads it.
	queueLock.Lock()
	drained.Store(true)
	close(queueStopped)
	d.Terminate()
	queueLock.Unlock()

	l := fyne.CurrentApp().Lifecycle().(*app.Lifecycle)
	if f := l.OnStopped(); f != nil {
		l.QueueEvent(f)
	}
}

// nextWake is how long the loop may wait for events before it has to run again:
// until the next frame slot while something is pending, a long idle wait otherwise.
func (d *gLDriver) nextWake(lastFrame time.Time, frameInterval time.Duration) time.Duration {
	if queuedFuncs.Load() > 0 {
		return 0
	}
	nextFrame := time.Until(lastFrame.Add(frameInterval))
	if d.windowNeedsFrame() {
		return nextFrame
	}
	if next, running := d.animation.NextTick(); running {
		// An animation that holds still says until when: a blinking cursor must not
		// keep the loop awake at the frame rate.
		return max(nextFrame, min(time.Until(next), idleWakeInterval))
	}
	return idleWakeInterval
}

// windowNeedsFrame reports whether any window has work for the next frame: a dirty
// canvas, a pending resize or a mouse move not processed yet.
func (d *gLDriver) windowNeedsFrame() bool {
	for _, win := range d.windows {
		w := win.(*window)
		if w.closing {
			continue
		}
		if w.shouldExpand || !w.mousePosUpdateProcessed || (w.visible && w.canvas.IsDirty()) {
			return true
		}
		if w.viewport != nil && w.viewport.ShouldClose() {
			return true
		}
	}
	return false
}

// waitForEvents processes pending window events, waiting up to timeout for one to
// arrive. A timeout of zero or less only polls.
func (d *gLDriver) waitForEvents(timeout time.Duration) {
	if timeout <= 0 {
		d.pollEvents()
		return
	}

	sleeping.Store(true)
	select {
	case <-d.done:
		sleeping.Store(false)
		return
	default:
	}
	if queuedFuncs.Load() > 0 {
		sleeping.Store(false)
		d.pollEvents()
		return
	}
	d.waitEvents(timeout)
	sleeping.Store(false)
}

func (d *gLDriver) destroyWindow(w *window, index int) {
	w.visible = false
	w.viewport.Destroy()
	w.destroy(d)

	if index < len(d.windows)-1 {
		copy(d.windows[index:], d.windows[index+1:])
	}
	d.windows[len(d.windows)-1] = nil
	d.windows = d.windows[:len(d.windows)-1]

	if len(d.windows) == 0 {
		d.Quit()
	}
}

func (d *gLDriver) repaintWindow(w *window) bool {
	canvas := w.canvas
	freed := false
	if canvas.EnsureMinSize() {
		w.shouldExpand = true
	}
	freed = canvas.FreeDirtyTextures() > 0

	updateGLContext(w)
	canvas.paint(canvas.Size())

	view := w.viewport
	visible := w.visible

	if view != nil && visible {
		w.frame.requestFrame()
		view.SwapBuffers()
	}

	// mark that we have walked the window and don't
	// need to walk it again to mark caches alive
	w.lastWalkedTime = time.Now()
	return freed
}

// refreshWindow requests that the specified window be redrawn
func refreshWindow(w *window) {
	w.canvas.SetDirty()
}

func updateGLContext(w *window) {
	canvas := w.canvas
	size := canvas.Size()

	// On X11 the framebuffer size is a live query and may differ from the canvas
	// until the resize callback has run, so pass the real drawable size.
	fbWidth, fbHeight := w.viewport.GetFramebufferSize()
	if fbWidth <= 0 || fbHeight <= 0 {
		fbWidth = int(float32(scale.ToScreenCoordinate(canvas, size.Width)) * canvas.texScale)
		fbHeight = int(float32(scale.ToScreenCoordinate(canvas, size.Height)) * canvas.texScale)
	}

	canvas.Painter().SetFrameBufferScale(canvas.texScale)
	canvas.Painter().SetOutputSize(fbWidth, fbHeight)
}

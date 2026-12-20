// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build freebsd || linux || darwin || windows || openbsd

package app

import (
	"sync"
	"sync/atomic"

	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/driver/mobile/event/lifecycle"
	"fyne.io/fyne/v2/internal/driver/mobile/gl"

	// Initialize necessary mobile functionality, such as logging.
	_ "fyne.io/fyne/v2/internal/driver/mobile/mobileinit"
)

// Main is called by the main.main function to run the mobile application.
//
// It calls f on the App, in a separate goroutine, as some OS-specific
// libraries require being on 'the main thread'.
func Main(f func(App)) {
	main(f)
}

// App is how a GUI mobile application interacts with the OS.
type App interface {
	// Events returns the events channel. It carries events from the system to
	// the app. The type of such events include:
	//  - lifecycle.Event
	//  - mouse.Event
	//  - paint.Event
	//  - size.Event
	//  - touch.Event
	// from the golang.org/x/mobile/event/etc packages. Other packages may
	// define other event types that are carried on this channel.
	Events() <-chan any

	// Send sends an event on the events channel. It does not block.
	Send(event any)

	// Publish flushes any pending drawing commands, such as OpenGL calls, and
	// swaps the back buffer to the screen.
	Publish() PublishResult

	// TODO: replace filters (and the Events channel) with a NextEvent method?

	// Filter calls each registered event filter function in sequence.
	Filter(event any) any

	// RegisterFilter registers a event filter function to be called by Filter. The
	// function can return a different event, or return nil to consume the event,
	// but the function can also return its argument unchanged, where its purpose
	// is to trigger a side effect rather than modify the event.
	RegisterFilter(f func(any) any)

	ShowVirtualKeyboard(KeyboardType)
	HideVirtualKeyboard()
	ShowFileOpenPicker(func(string, func()), *FileFilter)
	ShowFileSavePicker(func(string, func()), *FileFilter, string)
}

// FileFilter is a filter of files.
type FileFilter struct {
	Extensions []string
	MimeTypes  []string

	// Multiple asks the picker to allow several files; the callback then receives
	// their URIs separated by newlines. Only Android honours it, iOS returns one.
	Multiple bool
}

// PublishResult is the result of an App.Publish call.
type PublishResult struct {
	// BackBufferPreserved is whether the contents of the back buffer was
	// preserved. If false, the contents are undefined.
	BackBufferPreserved bool
}

var theApp = &app{
	events:         async.NewUnboundedChan[any](),
	lifecycleStage: lifecycle.StageDead,
	publish:        make(chan struct{}),
	publishResult:  make(chan PublishResult),
	bgCh:           make(chan struct{}),
}

func init() {
	theApp.glctx, theApp.worker = gl.NewContext()
}

type app struct {
	filters []func(any) any

	events         *async.UnboundedChan[any]
	lifecycleStage lifecycle.Stage
	publish        chan struct{}
	publishResult  chan PublishResult

	glctx  gl.Context
	worker gl.Worker

	bgMu         sync.Mutex
	backgrounded atomic.Bool
	bgCh         chan struct{}

	glContextGen atomic.Uint64

	memWarnMu       sync.Mutex
	onMemoryWarning func()
}

// IsBackgrounded reports whether the platform has moved the app into the
// background and paused GPU rendering (iOS).
func IsBackgrounded() bool {
	return theApp.backgrounded.Load()
}

// GLContextGeneration returns a monotonically increasing counter bumped each
// time the native OpenGL ES context is torn down (e.g. iOS scene disconnect),
// so the driver resets compiled shaders and texture handles before reusing GL.
func GLContextGeneration() uint64 {
	return theApp.glContextGen.Load()
}

// SetMemoryWarningHandler registers a callback invoked on OS memory warnings
// before Go GC runs, allowing the mobile driver to purge Fyne caches.
func SetMemoryWarningHandler(fn func()) {
	theApp.memWarnMu.Lock()
	theApp.onMemoryWarning = fn
	theApp.memWarnMu.Unlock()
}

func (a *app) notifyMemoryWarning() {
	a.memWarnMu.Lock()
	fn := a.onMemoryWarning
	a.memWarnMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (a *app) setBackgrounded(bg bool) {
	a.bgMu.Lock()
	prev := a.backgrounded.Swap(bg)
	if bg && !prev {
		close(a.bgCh)
	} else if !bg && prev {
		a.bgCh = make(chan struct{})
	}
	a.bgMu.Unlock()
	if bg {
		resetPainting()
	}
	if a.worker != nil {
		a.worker.SetDropped(bg)
	}
}

func (a *app) Events() <-chan any {
	return a.events.Out()
}

func (a *app) Send(event any) {
	a.events.In() <- event
}

func (a *app) Publish() PublishResult {
	a.bgMu.Lock()
	if a.backgrounded.Load() {
		a.bgMu.Unlock()
		resetPainting()
		return PublishResult{}
	}
	bgCh := a.bgCh
	a.bgMu.Unlock()

	// gl.Flush is a lightweight (on modern GL drivers) blocking call
	// that ensures all GL functions pending in the gl package have
	// been passed onto the GL driver before the app package attempts
	// to swap the screen buffer.
	//
	// This enforces that the final receive (for this paint cycle) on
	// gl.WorkAvailable happens before the send on endPaint.
	a.glctx.Flush()
	select {
	case a.publish <- struct{}{}:
	case <-bgCh:
		resetPainting()
		return PublishResult{}
	}
	select {
	case res := <-a.publishResult:
		return res
	case <-bgCh:
		resetPainting()
		return PublishResult{}
	}
}

func (a *app) Filter(event any) any {
	for _, f := range a.filters {
		event = f(event)
	}
	return event
}

func (a *app) RegisterFilter(f func(any) any) {
	a.filters = append(a.filters, f)
}

func (a *app) ShowVirtualKeyboard(keyboard KeyboardType) {
	driverShowVirtualKeyboard(keyboard)
}

func (a *app) HideVirtualKeyboard() {
	driverHideVirtualKeyboard()
}

func (a *app) ShowFileOpenPicker(callback func(string, func()), filter *FileFilter) {
	driverShowFileOpenPicker(callback, filter)
}

func (a *app) ShowFileSavePicker(callback func(string, func()), filter *FileFilter, filename string) {
	driverShowFileSavePicker(callback, filter, filename)
}

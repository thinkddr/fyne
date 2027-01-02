// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && ios

package app

/*
#cgo CFLAGS: -x objective-c -DGL_SILENCE_DEPRECATION
#cgo LDFLAGS: -framework Foundation -framework UIKit -framework CoreGraphics -framework MobileCoreServices -framework GLKit -framework OpenGLES -framework QuartzCore -framework UserNotifications -framework BackgroundTasks
#include <sys/utsname.h>
#include <stdint.h>
#include <stdbool.h>
#include <pthread.h>
#include <UIKit/UIKit.h>
#import <GLKit/GLKit.h>

extern struct utsname sysInfo;

void runApp(void);
void makeCurrentContext(GLintptr ctx);
void swapBuffers(GLintptr ctx);
uint64_t threadID();

bool isDark();
void showKeyboard(int keyboardType);
void hideKeyboard();

void showFileOpenPicker(char* mimes, char *exts);
void showFileSavePicker(char* mimes, char *exts);
void closeFileResource(void* urlPtr);

void completeBackgroundRefresh(uintptr_t task, bool ok, double next);

bool remoteNotificationsDeclared(void);
void registerForRemoteNotifications(void);
void completeRemoteNotification(uintptr_t handler, int result);
*/
import "C"

import (
	"errors"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"fyne.io/fyne/v2/internal/driver/mobile/event/lifecycle"
	"fyne.io/fyne/v2/internal/driver/mobile/event/mouse"
	"fyne.io/fyne/v2/internal/driver/mobile/event/paint"
	"fyne.io/fyne/v2/internal/driver/mobile/event/size"
	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
	"fyne.io/fyne/v2/internal/urlhandler"
)

var initThreadID uint64

func init() {
	// Lock the goroutine responsible for initialization to an OS thread.
	// This means the goroutine running main (and calling the run function
	// below) is locked to the OS thread that started the program. This is
	// necessary for the correct delivery of UIKit events to the process.
	//
	// A discussion on this topic:
	// https://groups.google.com/forum/#!msg/golang-nuts/IiWZ2hUuLDA/SNKYYZBelsYJ
	runtime.LockOSThread()
	initThreadID = uint64(C.threadID())
	// iOS can launch the app with no scene (an app refresh task, a background
	// notification): what waits for the first scene waits for UIKit to connect one.
	background.waitsForScene = true
	// Background remote notifications (remote.go): the background mode is read from
	// Info.plist, which is there before UIKit launches.
	remote.declared = func() bool { return bool(C.remoteNotificationsDeclared()) }
	remote.register = func() { C.registerForRemoteNotifications() }
}

func main(f func(App)) {
	//if tid := uint64(C.threadID()); tid != initThreadID {
	//	log.Fatalf("app.Run called on thread %d, but app.init ran on %d", tid, initThreadID)
	//}

	go func() {
		f(theApp)
		// TODO(crawshaw): trigger runApp to return
	}()
	C.runApp()
	panic("unexpected return from app.runApp")
}

var pixelsPerPt float32

var DisplayMetrics struct {
	WidthPx  int
	HeightPx int
}

func GoBack() {
	// Apple do not permit apps to exit in any way other than user pressing home button / gesture
}

//export setDisplayMetrics
func setDisplayMetrics(width, height int, scale int) {
	DisplayMetrics.WidthPx = width
	DisplayMetrics.HeightPx = height
}

//export setScreen
func setScreen(scale float32) {
	C.uname(&C.sysInfo)
	name := C.GoString(&C.sysInfo.machine[0])

	var v float32

	switch {
	case strings.HasPrefix(name, "iPhone"):
		v = 163
	case strings.HasPrefix(name, "iPad"):
		// TODO: is there a better way to distinguish the iPad Mini?
		switch name {
		case "iPad2,5", "iPad2,6", "iPad2,7", "iPad4,4", "iPad4,5", "iPad4,6", "iPad4,7":
			v = 163 // iPad Mini
		default:
			v = 132
		}
	default:
		v = 163 // names like i386 and x86_64 are the simulator
	}

	if v == 0 {
		log.Printf("unknown machine: %s", name)
		v = 163 // emergency fallback
	}

	pixelsPerPt = v * scale / 72
}

//export updateConfig
func updateConfig(width, height, orientation, top, bottom, left, right, home int32) {
	// UIKit sends the current view pixels, already oriented and scaled.
	// Orientation describes them; it must not rotate the dimensions again.
	o := size.OrientationUnknown
	switch orientation {
	case C.UIInterfaceOrientationPortrait, C.UIInterfaceOrientationPortraitUpsideDown:
		o = size.OrientationPortrait
	case C.UIInterfaceOrientationLandscapeLeft, C.UIInterfaceOrientationLandscapeRight:
		o = size.OrientationLandscape
	}

	theApp.events.In() <- size.Event{
		WidthPx:       int(width),
		HeightPx:      int(height),
		WidthPt:       float32(width) / pixelsPerPt,
		HeightPt:      float32(height) / pixelsPerPt,
		InsetTopPx:    int(top),
		InsetBottomPx: int(bottom),
		HomeInsetPx:   int(home),
		InsetLeftPx:   int(left),
		InsetRightPx:  int(right),
		PixelsPerPt:   pixelsPerPt,
		Orientation:   o,
		DarkMode:      bool(C.isDark()),
	}
	if !theApp.backgrounded.Load() {
		theApp.events.In() <- paint.Event{External: true}
	}
}

// activeTouches maps native UITouch* pointers to touch.Sequence slots without
// panicking if iOS drops touchesEnded/touchesCancelled across system gestures
// or background transitions.
var activeTouches touchTracker

// touchSamples are the positions that a pen went through before the touch that is about to
// be sent. Only the UI thread uses it.
var touchSamples []touch.Sample

//export addTouchSample
func addTouchSample(x, y, pressure float32) {
	touchSamples = append(touchSamples, touch.Sample{X: x, Y: y, Pressure: pressure})
}

//export sendTouch
func sendTouch(cTouch, cTouchType, cTool uintptr, x, y, pressure float32) {
	earlier := touchSamples
	touchSamples = nil
	t := touch.Type(cTouchType)
	seq, ok := activeTouches.assign(cTouch, t)
	if !ok {
		return
	}

	theApp.events.In() <- touch.Event{
		X:        x,
		Y:        y,
		Sequence: seq,
		Type:     t,
		Tool:     touch.Tool(cTool),
		Pressure: pressure,
		Earlier:  earlier,
	}
}

//export pencilDoubleTapped
func pencilDoubleTapped() { theApp.events.In() <- touch.PenTapEvent{} }

//export wheelScrolled
func wheelScrolled(x, y, dx, dy float32) {
	theApp.events.In() <- mouse.ScrollEvent{X: x, Y: y, ScrollX: dx, ScrollY: dy, Precise: true}
}

//export cancelAllTouches
func cancelAllTouches() {
	for _, seq := range activeTouches.cancelAll() {
		theApp.events.In() <- touch.Event{
			Sequence: seq,
			Type:     touch.TypeCancel,
		}
	}
}

//export lifecycleDead
func lifecycleDead() { theApp.sendLifecycle(lifecycle.StageDead) }

//export lifecycleAlive
func lifecycleAlive() { theApp.sendLifecycle(lifecycle.StageAlive) }

//export lifecycleVisible
func lifecycleVisible() { theApp.sendLifecycle(lifecycle.StageVisible) }

//export lifecycleFocused
func lifecycleFocused() { theApp.sendLifecycle(lifecycle.StageFocused) }

//export lifecycleMemoryWarning
func lifecycleMemoryWarning() {
	cleanCaches()
}

//export urlOpened
func urlOpened(raw *C.char) {
	if raw != nil {
		urlhandler.Deliver(C.GoString(raw))
	}
}

// painting is true from BeginPaint until drawloop takes the publish that ends
// the frame (or CancelPaint aborts it). The UI thread reads it, so it is atomic.
var (
	painting      atomic.Bool
	cancelPaintCh = make(chan struct{}, 1)
)

// BeginPaint records that the driver is about to queue a frame's GL calls and
// will follow them with a Publish.
func BeginPaint() {
	if theApp.backgrounded.Load() {
		return
	}
	select {
	case <-cancelPaintCh:
	default:
	}
	painting.Store(true)
}

// CancelPaint aborts an in-flight BeginPaint that returned early or panicked
// before calling Publish, waking drawloop so the iOS main thread never hangs.
func CancelPaint() {
	resetPainting()
}

func resetPainting() {
	painting.Store(false)
	select {
	case cancelPaintCh <- struct{}{}:
	default:
	}
}

func (a *app) currentBgCh() <-chan struct{} {
	a.bgMu.Lock()
	ch := a.bgCh
	a.bgMu.Unlock()
	return ch
}

//export enterBackground
func enterBackground() {
	theApp.setBackgrounded(true)
}

//export leaveBackground
func leaveBackground() {
	theApp.setBackgrounded(false)
}

//export isBackgrounded
func isBackgrounded() C.bool {
	return C.bool(theApp.backgrounded.Load())
}

//export resetGLContext
func resetGLContext() {
	theApp.glContextGen.Add(1)
}

// needsDraw reports what the UI thread should run on the next display link tick:
// 0 = idle, 1 = active frame paint (present via GLKView.display),
// 2 = off-frame GL maintenance (drain via drainGLWork without presenting).
//
//export needsDraw
func needsDraw() C.int {
	if theApp.backgrounded.Load() {
		return 0
	}
	if painting.Load() {
		return 1
	}
	if theApp.worker.HasWork() {
		return 2
	}
	return 0
}

//export drainGLWork
func drainGLWork() {
	if theApp.backgrounded.Load() {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	theApp.worker.DoWork()
}

//export drawloop
func drawloop() {
	if theApp.backgrounded.Load() {
		painting.Store(false)
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	bgCh := theApp.currentBgCh()
	workAvailable := theApp.worker.WorkAvailable()
	for {
		if theApp.backgrounded.Load() {
			painting.Store(false)
			return
		}
		theApp.worker.DoWork() // returns straight away when nothing is queued

		if !painting.Load() || theApp.backgrounded.Load() {
			return // no frame is coming, so hand the thread back to UIKit
		}

		select {
		case <-bgCh:
			painting.Store(false)
			return
		case <-cancelPaintCh:
			if !painting.Load() {
				return
			}
		case <-workAvailable: // loop round and run it
		case <-theApp.publish:
			painting.Store(false)
			select {
			case theApp.publishResult <- PublishResult{}:
			case <-bgCh:
			}
			return
		}
	}
}

//export startloop
func startloop(ctx C.GLintptr) {
	go theApp.loop(ctx)
}

// loop is the primary drawing loop.
//
// After UIKit has captured the initial OS thread for processing UIKit
// events in runApp, it starts loop on another goroutine. It is locked
// to an OS thread for its OpenGL context.
func (a *app) loop(ctx C.GLintptr) {
	runtime.LockOSThread()
	C.makeCurrentContext(ctx)

	workAvailable := a.worker.WorkAvailable()

	for {
		select {
		case <-workAvailable:
			a.worker.DoWork()
		case <-theApp.publish:
		loop1:
			for {
				select {
				case <-workAvailable:
					a.worker.DoWork()
				default:
					break loop1
				}
			}
			C.swapBuffers(ctx)
			theApp.publishResult <- PublishResult{}
		}
	}
}

func cStringsForFilter(filter *FileFilter) (*C.char, *C.char) {
	if filter == nil {
		return C.CString(""), C.CString("")
	}
	mimes := strings.Join(filter.MimeTypes, "|")

	// extensions must have the '.' removed for UTI lookups on iOS
	extList := make([]string, 0, len(filter.Extensions))
	for _, ext := range filter.Extensions {
		ext = strings.TrimPrefix(ext, ".")
		if ext != "" {
			extList = append(extList, ext)
		}
	}
	exts := strings.Join(extList, "|")

	return C.CString(mimes), C.CString(exts)
}

// driverShowVirtualKeyboard requests the driver to show a virtual keyboard for text input
func driverShowVirtualKeyboard(keyboard KeyboardType) {
	C.showKeyboard(C.int(int32(keyboard)))
}

// driverHideVirtualKeyboard requests the driver to hide any visible virtual keyboard
func driverHideVirtualKeyboard() {
	C.hideKeyboard()
}

var fileCallback fileCallbackSlot

//export filePickerReturned
func filePickerReturned(str *C.char, urlPtr unsafe.Pointer) {
	cb := fileCallback.take()
	if cb == nil {
		if urlPtr != nil {
			C.closeFileResource(urlPtr)
		}
		return
	}

	var closeOnce sync.Once
	cb(C.GoString(str), func() {
		closeOnce.Do(func() {
			C.closeFileResource(urlPtr)
		})
	})
}

func driverShowFileOpenPicker(callback func(string, func()), filter *FileFilter) {
	fileCallback.set(callback)

	mimeStr, extStr := cStringsForFilter(filter)
	defer C.free(unsafe.Pointer(mimeStr))
	defer C.free(unsafe.Pointer(extStr))

	C.showFileOpenPicker(mimeStr, extStr)
}

func driverShowFileSavePicker(callback func(string, func()), filter *FileFilter, filename string) {
	fileCallback.set(callback)

	mimeStr, extStr := cStringsForFilter(filter)
	defer C.free(unsafe.Pointer(mimeStr))
	defer C.free(unsafe.Pointer(extStr))

	C.showFileSavePicker(mimeStr, extStr)
}

//export sceneWillConnect
func sceneWillConnect() { background.connectScene() }

//export launchFinished
func launchFinished(inBackground, protectedData C.bool) {
	background.launchFinished(bool(inBackground), bool(protectedData))
}

//export protectedDataChanged
func protectedDataChanged(available C.bool) { background.setProtectedData(bool(available)) }

//export backgroundRefreshInterval
func backgroundRefreshInterval() C.double { return C.double(background.refreshInterval().Seconds()) }

//export backgroundRefreshReceived
func backgroundRefreshReceived(task C.uintptr_t) {
	background.receiveRefresh(uintptr(task), func(ok bool, next time.Duration) {
		C.completeBackgroundRefresh(task, C.bool(ok), C.double(next.Seconds()))
	})
}

//export backgroundRefreshStarted
func backgroundRefreshStarted(task C.uintptr_t) { background.startRefresh(uintptr(task)) }

//export backgroundRefreshExpired
func backgroundRefreshExpired(task C.uintptr_t) { background.expireRefresh(uintptr(task)) }

//export remoteTokenReceived
func remoteTokenReceived(token, failure *C.char) {
	if failure != nil {
		remote.tokenReceived("", errors.New(C.GoString(failure)))
		return
	}
	remote.tokenReceived(C.GoString(token), nil)
}

//export remoteNotificationReceived
func remoteNotificationReceived(handler C.uintptr_t) {
	remote.receiveNotification(func(r RemoteResult) {
		C.completeRemoteNotification(handler, C.int(r))
	})
}

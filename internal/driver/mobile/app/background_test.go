// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package app

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fyne.io/fyne/v2/internal/driver/mobile/gl"
)

func TestFirstSceneRunsAtOnceWithoutScenes(t *testing.T) {
	b := &backgroundState{}
	ran := false
	b.onFirstScene(func() { ran = true })
	if !ran {
		t.Fatal("a platform without scenes must run the function at once")
	}
	if b.launchedWithoutScene() {
		t.Fatal("a platform without scenes is never launched without one")
	}
}

func TestFirstSceneWaitsForTheSceneAndKeepsTheOrder(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	var order []string
	b.onFirstScene(func() { order = append(order, "first") })
	b.onFirstScene(func() {
		order = append(order, "second")
		// Registered while connecting: the scene is already there.
		b.onFirstScene(func() { order = append(order, "nested") })
	})
	b.launchFinished(true, true)
	if len(order) != 0 {
		t.Fatalf("ran before any scene: %v", order)
	}
	if !b.launchedWithoutScene() {
		t.Fatal("a background launch without a scene is not reported")
	}
	b.connectScene()
	if want := []string{"first", "second", "nested"}; !slices.Equal(order, want) {
		t.Fatalf("got %v, want %v", order, want)
	}
	if b.launchedWithoutScene() {
		t.Fatal("still reported as without scene after one connected")
	}
	b.connectScene()
	b.onFirstScene(func() { order = append(order, "late") })
	if want := []string{"first", "second", "nested", "late"}; !slices.Equal(order, want) {
		t.Fatalf("a second scene or a late registration: got %v, want %v", order, want)
	}
}

func TestProtectedDataFollowsThePlatform(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	if !b.protectedDataAvailable() {
		t.Fatal("protected data must be assumed available until the platform says otherwise")
	}
	b.launchFinished(true, false)
	if b.protectedDataAvailable() {
		t.Fatal("a launch with the device locked reports protected data")
	}
	b.setProtectedData(true)
	if !b.protectedDataAvailable() {
		t.Fatal("unlocking is not seen")
	}
}

type completion struct {
	ok   bool
	next time.Duration
}

func TestRefreshWithoutHandlerFailsWithoutRescheduling(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	got := make(chan completion, 2)
	b.receiveRefresh(1, func(ok bool, next time.Duration) { got <- completion{ok, next} })
	b.startRefresh(1)
	if c := <-got; c.ok || c.next != 0 {
		t.Fatalf("got %+v, want a failure that requests nothing", c)
	}
	if b.refreshInterval() != 0 {
		t.Fatal("an app without a handler must not request refreshes")
	}
}

func TestRefreshCompletesWithTheHandlerResult(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	retry := time.Duration(0)
	b.onBackgroundRefresh(30*time.Minute, func(context.Context) (bool, time.Duration) { return true, retry })
	if b.refreshInterval() != 30*time.Minute {
		t.Fatal("the interval is not the one registered")
	}
	got := make(chan completion, 2)
	done := func(ok bool, next time.Duration) { got <- completion{ok, next} }
	b.receiveRefresh(1, done)
	b.startRefresh(1)
	if c := <-got; !c.ok || c.next != 30*time.Minute {
		t.Fatalf("got %+v, want success and the regular interval", c)
	}
	retry = 5 * time.Minute
	b.receiveRefresh(2, done)
	b.startRefresh(2)
	if c := <-got; !c.ok || c.next != 5*time.Minute {
		t.Fatalf("got %+v, want the handler's retry", c)
	}
}

func TestRefreshHandlerPanicFailsInsteadOfCrashing(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	b.onBackgroundRefresh(30*time.Minute, func(context.Context) (bool, time.Duration) { panic("handler bug") })
	got := make(chan completion, 2)
	b.receiveRefresh(1, func(ok bool, next time.Duration) { got <- completion{ok, next} })
	b.startRefresh(1)
	select {
	case c := <-got:
		if c.ok || c.next != 30*time.Minute {
			t.Fatalf("got %+v, want a failure with the regular interval", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a panicking handler never completed the task")
	}
	select {
	case c := <-got:
		t.Fatalf("completed twice: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestExpiredRefreshCancelsAndCompletesOnce(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	started, released := make(chan struct{}), make(chan struct{})
	b.onBackgroundRefresh(time.Hour, func(ctx context.Context) (bool, time.Duration) {
		close(started)
		<-ctx.Done()
		<-released
		return true, time.Minute
	})
	got := make(chan completion, 2)
	b.receiveRefresh(7, func(ok bool, next time.Duration) { got <- completion{ok, next} })
	b.startRefresh(7)
	<-started
	b.expireRefresh(7)
	if c := <-got; c.ok || c.next != time.Hour {
		t.Fatalf("got %+v, want a failure now, with the regular interval", c)
	}
	close(released) // the handler returns late: nothing else is reported
	time.Sleep(20 * time.Millisecond)
	select {
	case c := <-got:
		t.Fatalf("the task completed twice: %+v", c)
	default:
	}
	b.expireRefresh(7) // an expiration after completion is ignored
	select {
	case c := <-got:
		t.Fatalf("an expiration after completion was reported: %+v", c)
	default:
	}
}

func TestExpiredRefreshWaitsForTheHandlerToLetGo(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	started := make(chan struct{})
	var letGo time.Time
	b.onBackgroundRefresh(time.Hour, func(ctx context.Context) (bool, time.Duration) {
		close(started)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond) // releasing a lock in the shared container
		letGo = time.Now()
		return true, time.Minute
	})
	got := make(chan time.Time, 2)
	var c completion
	b.receiveRefresh(8, func(ok bool, next time.Duration) {
		c = completion{ok, next}
		got <- time.Now()
	})
	b.startRefresh(8)
	<-started
	b.expireRefresh(8)
	done := <-got
	if done.Before(letGo) || letGo.IsZero() {
		t.Fatal("the task completed before the handler let go")
	}
	if c.ok || c.next != time.Hour {
		t.Fatalf("got %+v, want a failure with the regular interval, whatever the handler says", c)
	}
	select {
	case <-got:
		t.Fatal("the task completed twice")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestExpiredRefreshDoesNotWaitForeverForTheHandler(t *testing.T) {
	defer func(g time.Duration) { expireGrace = g }(expireGrace)
	expireGrace = 30 * time.Millisecond
	b := &backgroundState{waitsForScene: true}
	stuck := make(chan struct{})
	defer close(stuck)
	b.onBackgroundRefresh(time.Hour, func(context.Context) (bool, time.Duration) {
		<-stuck
		return true, 0
	})
	got := make(chan completion, 1)
	b.receiveRefresh(9, func(ok bool, next time.Duration) { got <- completion{ok, next} })
	b.startRefresh(9)
	b.expireRefresh(9)
	select {
	case c := <-got:
		if c.ok {
			t.Fatalf("got %+v, want a failure", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an expired task waited for a handler that never returns")
	}
}

// The expiration handler is set before the handler starts on the main thread: an
// expiration that comes first completes the task at once, and the handler never runs.
func TestRefreshExpiredBeforeItStarts(t *testing.T) {
	b := &backgroundState{waitsForScene: true}
	ran := false
	b.onBackgroundRefresh(time.Hour, func(context.Context) (bool, time.Duration) {
		ran = true
		return true, 0
	})
	got := make(chan completion, 2)
	b.receiveRefresh(10, func(ok bool, next time.Duration) { got <- completion{ok, next} })
	b.expireRefresh(10)
	select {
	case c := <-got:
		if c.ok || c.next != time.Hour {
			t.Fatalf("got %+v, want a failure with the regular interval", c)
		}
	case <-time.After(time.Second):
		t.Fatal("a task that expired before its handler started was not completed")
	}
	b.startRefresh(10)
	time.Sleep(20 * time.Millisecond)
	if ran {
		t.Fatal("the handler ran for a task that had already expired")
	}
	select {
	case c := <-got:
		t.Fatalf("the task completed twice: %+v", c)
	default:
	}
}

func TestClearingTheRefreshHandler(t *testing.T) {
	b := &backgroundState{}
	b.onBackgroundRefresh(time.Hour, func(context.Context) (bool, time.Duration) { return true, 0 })
	b.onBackgroundRefresh(time.Hour, nil)
	if b.refreshInterval() != 0 {
		t.Fatal("a nil handler must stop requesting refreshes")
	}
}

// The native side cannot be compiled on Linux: these contracts pin what it must do.
func TestIOSBackgroundRefreshBridge(t *testing.T) {
	m := string(iosGeometrySource(t, "darwin_ios.m"))
	for _, required := range []string{
		"#import <BackgroundTasks/BackgroundTasks.h>",
		"objectForInfoDictionaryKey:@\"BGTaskSchedulerPermittedIdentifiers\"",
		"registerForTaskWithIdentifier:identifier usingQueue:nil launchHandler:",
		"task.expirationHandler = ^{",
		"backgroundRefreshReceived(handle);",
		"backgroundRefreshStarted(handle)",
		"backgroundRefreshExpired(handle)",
		"[task setTaskCompletedWithSuccess:ok ? YES : NO]",
		"BGAppRefreshTaskRequest alloc",
		"submitTaskRequest:request error:&error",
		"launchFinished(application.applicationState == UIApplicationStateBackground, application.isProtectedDataAvailable)",
		"applicationProtectedDataWillBecomeUnavailable",
		"applicationProtectedDataDidBecomeAvailable",
		"scheduleBackgroundRefresh(backgroundRefreshInterval())",
	} {
		if !strings.Contains(m, required) {
			t.Errorf("darwin_ios.m is missing %q", required)
		}
	}
	// Each task asks UIKit whether protected data is available before the handler runs:
	// the delegate notifications can reach a suspended app late.
	handler := sourceSection(t, m, "launchHandler:", "}];")
	if p, s := strings.Index(handler, "protectedDataChanged([UIApplication sharedApplication].isProtectedDataAvailable);"), strings.Index(handler, "backgroundRefreshStarted(handle);"); p < 0 || s < 0 || p > s {
		t.Error("the launch handler must refresh protected data availability before starting the handler")
	}
	// Go knows the task before it can expire: an expiration that beats the main thread
	// completes it instead of being lost.
	if r, e := strings.Index(handler, "backgroundRefreshReceived(handle);"), strings.Index(handler, "task.expirationHandler = ^{"); r < 0 || e < 0 || r > e {
		t.Error("the launch handler must record the task before setting its expiration handler")
	}
	// Registration must happen before launching finishes, or BGTaskScheduler throws.
	launch := sourceSection(t, m, "didFinishLaunchingWithOptions", "return YES;")
	if !strings.Contains(launch, "registerBackgroundRefresh();") {
		t.Error("the refresh task is not registered during didFinishLaunching")
	}
	// The first-scene functions run before the scene's URLs reach the app.
	connect := sourceSection(t, m, "willConnectToSession", "")
	if s, u := strings.Index(connect, "sceneWillConnect();"), strings.Index(connect, "openURLContexts:connectionOptions.URLContexts"); s < 0 || u < 0 || s > u {
		t.Error("sceneWillConnect must run before the connection URLs are delivered")
	}
	// A scene connected outside the foreground does not run them until it enters it.
	will := sourceSection(t, connect, "willConnectToSession", "connectWithOptions:(UISceneConnectionOptions *)")
	if !strings.Contains(will, "state != UISceneActivationStateForegroundActive && state != UISceneActivationStateForegroundInactive") ||
		!strings.Contains(will, "self.pendingConnection = connectionOptions;") || strings.Contains(will, "sceneWillConnect();") {
		t.Error("a scene connected outside the foreground must leave sceneWillConnect for its first foreground")
	}
	fg := sourceSection(t, m, "- (void)sceneWillEnterForeground:", "\n}\n")
	if !strings.Contains(fg, "[self connectPendingScene:scene];") {
		t.Error("sceneWillEnterForeground must connect a scene that connected in the background")
	}
	// A regular launch takes that path too (the scene connects unattached): should UIKit
	// skip sceneWillEnterForeground, the scene still connects before it is used.
	active := sourceSection(t, m, "- (void)sceneDidBecomeActive:", "\n}\n")
	if c, f := strings.Index(active, "[self connectPendingScene:scene];"), strings.Index(active, "lifecycleFocused();"); c < 0 || f < 0 || c > f {
		t.Error("sceneDidBecomeActive must connect a pending scene before the app is focused")
	}
	// Without ARC the pending options die with the property: releasing them before the
	// connection used them crashed every launch (SIGSEGV in the geometry probe).
	pending := sourceSection(t, m, "- (void)connectPendingScene:", "\n}\n")
	if c, r := strings.Index(pending, "[self goScene:scene connectWithOptions:pending];"), strings.Index(pending, "self.pendingConnection = nil;"); c < 0 || r < 0 || c > r {
		t.Error("the pending connection options must be released after the connection, not before")
	}
	if strings.Count(m, "scheduleBackgroundRefresh(backgroundRefreshInterval())") < 2 {
		t.Error("both the scene and the application background transitions must request a refresh")
	}
	g := string(iosGeometrySource(t, "darwin_ios.go"))
	// The bridge manages its references by hand (the scene options, the tasks, the
	// requests): it is only right compiled the way cgo compiles it, without ARC.
	if strings.Contains(g, "-fobjc-arc") {
		t.Error("darwin_ios.m is written for manual reference counting")
	}
	for _, required := range []string{
		"-framework BackgroundTasks", "background.waitsForScene = true",
		"//export sceneWillConnect", "//export launchFinished", "//export protectedDataChanged",
		"//export backgroundRefreshInterval", "//export backgroundRefreshReceived", "//export backgroundRefreshStarted", "//export backgroundRefreshExpired",
		"//export enterBackground", "//export leaveBackground", "//export isBackgrounded",
		"C.completeBackgroundRefresh(task",
	} {
		if !strings.Contains(g, required) {
			t.Errorf("darwin_ios.go is missing %q", required)
		}
	}
}

// iOS terminates any app that submits OpenGL ES work after returning from
// didEnterBackground (gpus_ReturnNotPermittedKillClient) or sends an invalid
// BGTask selector. Pin every guard in darwin_ios.m and verify Publish unblocks.
func TestIOSBackgroundRenderingSafetyContracts(t *testing.T) {
	m := string(iosGeometrySource(t, "darwin_ios.m"))
	if strings.Contains(m, "setTaskCompleted:") {
		t.Error("darwin_ios.m must call setTaskCompletedWithSuccess:, not nonexistent setTaskCompleted:")
	}
	for _, required := range []string{
		"#import <OpenGLES/ES2/gl.h>",
		"self.displayLink.paused = YES;",
		"glFinish();",
		"[EAGLContext setCurrentContext:nil];",
		"[app.controller pauseRendering];",
		"[app.controller resumeRendering];",
		"[self.controller pauseRendering];",
		"[self.controller resumeRendering];",
	} {
		if !strings.Contains(m, required) {
			t.Errorf("darwin_ios.m is missing background GPU guard %q", required)
		}
	}
	renderFn := sourceSection(t, m, "- (void)render:(CADisplayLink*)displayLink", "- (void)glkView:")
	if !strings.Contains(renderFn, "UIApplicationStateBackground") || !strings.Contains(renderFn, "isBackgrounded()") {
		t.Error("render: must refuse to draw when backgrounded")
	}
	glkFn := sourceSection(t, m, "- (void)glkView:(GLKView *)view drawInRect:", "#define TOUCH_TYPE_BEGIN")
	if !strings.Contains(glkFn, "UIApplicationStateBackground") || !strings.Contains(glkFn, "isBackgrounded()") {
		t.Error("glkView:drawInRect: must refuse to enter drawloop when backgrounded")
	}
}

type fakeGL struct {
	gl.Context
	dropped atomic.Bool
}

func (f *fakeGL) Flush()                         {}
func (f *fakeGL) WorkAvailable() <-chan struct{} { return nil }
func (f *fakeGL) DoWork()                        {}
func (f *fakeGL) HasWork() bool                  { return false }
func (f *fakeGL) SetDropped(drop bool)           { f.dropped.Store(drop) }

func TestPublishUnblocksOnEnterBackground(t *testing.T) {
	fg := &fakeGL{}
	a := &app{
		publish:       make(chan struct{}),
		publishResult: make(chan PublishResult),
		bgCh:          make(chan struct{}),
		glctx:         fg,
		worker:        fg,
	}

	done := make(chan PublishResult, 1)
	go func() {
		done <- a.Publish()
	}()

	time.Sleep(10 * time.Millisecond)
	a.setBackgrounded(true)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish() deadlocked after entering background")
	}
	if !fg.dropped.Load() {
		t.Fatal("setBackgrounded(true) did not put the GL worker in drop mode")
	}

	// Publishing while already backgrounded returns immediately.
	a.Publish()
	a.setBackgrounded(false)
	if fg.dropped.Load() {
		t.Fatal("setBackgrounded(false) did not restore the GL worker from drop mode")
	}
}

func TestIOSExtendedCrashPreventionContracts(t *testing.T) {
	m := string(iosGeometrySource(t, "darwin_ios.m"))
	g := string(iosGeometrySource(t, "darwin_ios.go"))

	// GLKViewController's own 30 FPS display link must stay permanently disabled.
	vdl := sourceSection(t, m, "- (void)viewDidLoad", "- (void)pauseRendering")
	for _, required := range []string{
		"self.paused = YES;",
		"self.resumeOnDidBecomeActive = NO;",
		"self.pauseOnWillResignActive = YES;",
		"self.preferredFramesPerSecond = 0;",
		"GLKViewDrawableDepthFormatNone",
		"NSRunLoopCommonModes",
		"[[[EAGLContext alloc] initWithAPI:kEAGLRenderingAPIOpenGLES2] autorelease]",
		"[[[GoInputView alloc] initWithFrame:CGRectMake(0, 0, 0, 0)] autorelease]",
	} {
		if !strings.Contains(vdl, required) {
			t.Errorf("viewDidLoad is missing %q", required)
		}
	}

	// pauseRendering must be idempotent so already-backgrounded calls never run glFinish.
	pauseFn := sourceSection(t, m, "- (void)pauseRendering {", "- (void)resumeRendering {")
	if w, e := strings.Index(pauseFn, "BOOL wasBackgrounded = isBackgrounded();"), strings.Index(pauseFn, "enterBackground();"); w < 0 || e < 0 || w > e {
		t.Error("pauseRendering must check isBackgrounded() before enterBackground()")
	}
	if !strings.Contains(pauseFn, "if (!wasBackgrounded && self.context != nil)") || !strings.Contains(pauseFn, "self.paused = YES;") {
		t.Error("pauseRendering must guard glFinish with !wasBackgrounded and keep GLKViewController paused")
	}

	// Scene disconnect and reconnect must tear down the previous controller and reset Go GL state.
	for _, required := range []string{
		"- (void)sceneDidDisconnect:(UIScene *)scene",
		"- (void)teardown",
		"resetGLContext();",
		"cancelAllTouches();",
		"drainGLWork();",
		"toClose = [url retain];",
		"[url release];",
		"if (UTI != nil)",
	} {
		if !strings.Contains(m, required) {
			t.Errorf("darwin_ios.m is missing %q", required)
		}
	}

	if strings.Contains(g, `panic("out of touchIDs")`) {
		t.Error("darwin_ios.go must not panic when touchIDs fills up")
	}
	for _, required := range []string{
		"//export cancelAllTouches",
		"//export resetGLContext",
		"//export drainGLWork",
		"func CancelPaint()",
	} {
		if !strings.Contains(g, required) {
			t.Errorf("darwin_ios.go is missing %q", required)
		}
	}

	// Verify auxiliary iOS Objective-C bridges wrap entry points in @autoreleasepool
	// and free native allocations.
	for _, rel := range []string{
		"../mobileinit/mobileinit_ios.m",
		"../clipboard_ios.m",
		"../file_ios.m",
		"../folder_ios.m",
		"../accessibility_ios.m",
		"../../../../app/app_mobile_ios.m",
		"../../../../internal/app/config_mobile_ios.m",
	} {
		src := string(iosGeometrySource(t, rel))
		if !strings.Contains(src, "@autoreleasepool") {
			t.Errorf("%s is missing @autoreleasepool", rel)
		}
	}
	fileGo := string(iosGeometrySource(t, "../file_ios.go"))
	if !strings.Contains(fileGo, "defer C.free(buf)") {
		t.Error("file_ios.go must free C.CBytes buffer on every Write")
	}
}

func TestTouchTrackerNeverPanicsAndCancelsAll(t *testing.T) {
	var tr touchTracker

	// Fill all 11 slots and attempt a 12th simultaneous touch: must never panic.
	for i := uintptr(1); i <= 11; i++ {
		seq, ok := tr.assign(i*16, 0) // touch.TypeBegin == 0
		if !ok {
			t.Fatalf("slot %d failed to allocate", i)
		}
		if int(seq) != int(i-1) {
			t.Fatalf("got seq %d, want %d", seq, i-1)
		}
	}
	if _, ok := tr.assign(999, 0); ok {
		t.Fatal("12th touch unexpectedly allocated a slot")
	}

	// End one finger and ensure its slot can be reused while others remain intact.
	if seq, ok := tr.assign(3*16, 2); !ok || seq != 2 { // touch.TypeEnd == 2
		t.Fatalf("ending finger 3 got (%d, %v), want (2, true)", seq, ok)
	}
	if seq, ok := tr.assign(777, 0); !ok || seq != 2 {
		t.Fatalf("reusing freed slot got (%d, %v), want (2, true)", seq, ok)
	}

	// Background / resignActive cancels all 11 active touches and clears every slot.
	cancelled := tr.cancelAll()
	if len(cancelled) != 11 {
		t.Fatalf("cancelAll returned %d touches, want 11", len(cancelled))
	}
	if seq, ok := tr.assign(1024, 0); !ok || seq != 0 {
		t.Fatalf("allocating after cancelAll got (%d, %v), want (0, true)", seq, ok)
	}
}

func TestMemoryWarningHandlerRuns(t *testing.T) {
	var called atomic.Bool
	a := &app{}
	a.memWarnMu.Lock()
	a.onMemoryWarning = func() { called.Store(true) }
	a.memWarnMu.Unlock()

	a.notifyMemoryWarning()
	if !called.Load() {
		t.Fatal("notifyMemoryWarning did not invoke registered handler")
	}
}

//go:build !no_glfw && !mobile

package glfw

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	intapp "fyne.io/fyne/v2/internal/app"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testHelperEnv makes TestMain run the named scenario of runTestHelper instead of
// the tests. Scenarios that shut the driver down or exit need their own process.
const testHelperEnv = "FYNE_GLFW_TEST_HELPER"

// BenchmarkRunOnMain measures the cost of calling a function
// on the main thread.
func BenchmarkRunOnMain(b *testing.B) {
	f := func() {}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		runOnMain(f)
	}
}

// BenchmarkRunOnDraw measures the cost of calling a function
// on the draw thread.
func BenchmarkRunOnDraw(b *testing.B) {
	f := func() {}
	w := createWindow("Test")
	w.create()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.RunWithContext(f)
	}
}

// TestRunOnMainWakesIdleLoop: the loop sleeps until the next event, so work sent
// from a goroutine must wake it instead of waiting for the idle timeout. Each round
// leaves the loop idle long enough to be asleep before sending.
func TestRunOnMainWakesIdleLoop(t *testing.T) {
	var slowest time.Duration
	for range 10 {
		time.Sleep(50 * time.Millisecond)
		start := time.Now()
		runOnMain(func() {})
		slowest = max(slowest, time.Since(start))
	}
	if slowest >= idleWakeInterval/2 {
		t.Fatalf("runOnMain waited %v for a sleeping loop; it should be woken at once", slowest)
	}
}

// TestDoFromGoroutineWithoutWaitWakesIdleLoop is the same for fyne.Do without
// waiting, which is how network results reach the interface.
func TestDoFromGoroutineWithoutWaitWakesIdleLoop(t *testing.T) {
	var slowest time.Duration
	for range 10 {
		time.Sleep(50 * time.Millisecond)
		ran := make(chan time.Time, 1)
		start := time.Now()
		d.DoFromGoroutine(func() { ran <- time.Now() }, false)
		select {
		case at := <-ran:
			slowest = max(slowest, at.Sub(start))
		case <-time.After(5 * time.Second):
			t.Fatal("the queued function never ran")
		}
	}
	if slowest >= idleWakeInterval/2 {
		t.Fatalf("a queued function waited %v for a sleeping loop", slowest)
	}
}

func TestNextWake(t *testing.T) {
	frame := time.Second / 60
	var idle time.Duration
	runOnMain(func() {
		// Let any pending frame of earlier tests go out first.
		for i := 0; i < 10 && d.windowNeedsFrame(); i++ {
			for _, w := range d.windows {
				w.(*window).ensurePositionProcessed()
				w.(*window).shouldExpand = false
			}
			d.drawSingleFrame()
		}
		idle = d.nextWake(time.Now(), frame)
	})
	assert.Equal(t, idleWakeInterval, idle, "with nothing to do the loop sleeps until the next event")

	w := createWindow("Next wake")
	defer w.Close()
	var soon, overdue time.Duration
	runOnMain(func() {
		w.visible = true
		w.canvas.SetDirty()
		soon = d.nextWake(time.Now(), frame)
		overdue = d.nextWake(time.Now().Add(-time.Second), frame)
	})
	assert.LessOrEqual(t, soon, frame, "a dirty canvas is painted at the next frame slot")
	assert.Greater(t, soon, time.Duration(0))
	assert.LessOrEqual(t, overdue, time.Duration(0), "an overdue frame is painted without waiting")
}

// TestNextWakeWithAnimation checks that the loop sleeps between the changes of an
// animation that holds still, like the blinking cursor, and not between the ones of an
// animation that moves.
func TestNextWakeWithAnimation(t *testing.T) {
	const still = 200 * time.Millisecond
	frame := time.Second / 60
	blink := fyne.NewAnimation(time.Hour, func(float32) { d.HoldAnimation(still) })
	move := fyne.NewAnimation(time.Hour, func(float32) {})
	var blinking, moving time.Duration
	runOnMain(func() {
		for i := 0; i < 10 && d.windowNeedsFrame(); i++ {
			for _, w := range d.windows {
				w.(*window).ensurePositionProcessed()
				w.(*window).shouldExpand = false
			}
			d.drawSingleFrame()
		}
		d.StartAnimation(blink)
		d.animation.TickAnimations() // picked up
		d.animation.TickAnimations()
		blinking = d.nextWake(time.Now(), frame)
		d.StartAnimation(move)
		d.animation.TickAnimations()
		d.animation.TickAnimations()
		moving = d.nextWake(time.Now(), frame)
		d.StopAnimation(blink)
		d.StopAnimation(move)
	})
	assert.Greater(t, blinking, still/2, "awake while the animation holds still")
	assert.LessOrEqual(t, blinking, still)
	assert.LessOrEqual(t, moving, frame, "an animation that moves is ticked on each frame")
}

// TestShutdownWithConcurrentDo quits a driver while goroutines keep sending it
// functions: none of them may panic and every caller waiting for its function
// must return.
func TestShutdownWithConcurrentDo(t *testing.T) {
	for range 3 {
		out, err := startTestHelper(t, "shutdown")
		require.NoError(t, err, out)
	}
}

// startTestHelper runs a scenario of runTestHelper in a child process, with env
// added to the environment of this process, and returns its output.
func startTestHelper(t *testing.T, scenario string, env ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$") //nolint:gosec // G204: re-runs this test binary's own helper
	cmd.Env = append(os.Environ(), testHelperEnv+"="+scenario)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// runTestHelper runs a scenario on the main goroutine of a child process started
// by startTestHelper and returns the exit code of the process.
func runTestHelper(scenario string) int {
	switch scenario {
	case "init":
		d.init()
		d.CreateWindow("No display").(*window).create()
		return 0
	case "shutdown":
		return runShutdownWithConcurrentDo()
	}
	fmt.Fprintln(os.Stderr, "unknown test helper scenario", scenario)
	return 2
}

func runShutdownWithConcurrentDo() int {
	l := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle)
	l.InitEventQueue()
	go l.RunEventQueue(d.DoFromGoroutine)

	var stop atomic.Bool
	var senders sync.WaitGroup
	for i := range 8 {
		senders.Go(func() {
			for !stop.Load() {
				runOnMainWithWait(func() {}, i%2 == 0)
			}
		})
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		d.Quit()
	}()
	d.Run()

	stop.Store(true)
	returned := make(chan struct{})
	go func() {
		senders.Wait()
		close(returned)
	}()
	select {
	case <-returned:
		return 0
	case <-time.After(5 * time.Second):
		fmt.Fprintln(os.Stderr, "a caller of runOnMainWithWait never returned after shutdown")
		return 1
	}
}

// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin || linux || openbsd || freebsd

package gl

/*
#cgo ios          LDFLAGS: -framework OpenGLES
#cgo darwin,!ios  LDFLAGS: -framework OpenGL
#cgo linux        LDFLAGS: -lGLESv2
#cgo openbsd      LDFLAGS: -L/usr/X11R6/lib/ -lGLESv2
#cgo freebsd      LDFLAGS: -L/usr/local/lib/ -lGLESv2

#cgo android      CFLAGS: -Dos_android
#cgo ios          CFLAGS: -Dos_ios
#cgo darwin,!ios  CFLAGS: -Dos_macos
#cgo darwin       CFLAGS: -DGL_SILENCE_DEPRECATION
#cgo linux        CFLAGS: -Dos_linux
#cgo openbsd      CFLAGS: -Dos_openbsd
#cgo freebsd      CFLAGS: -Dos_freebsd
#cgo openbsd      CFLAGS: -I/usr/X11R6/include/
#cgo freebsd      CFLAGS: -I/usr/local/include/

#include <stdint.h>
#include "work.h"

uintptr_t process(struct fnargs* cargs, char* parg0, char* parg1, char* parg2, int count) {
	uintptr_t ret;

	ret = processFn(&cargs[0], parg0);
	if (count > 1) {
		ret = processFn(&cargs[1], parg1);
	}
	if (count > 2) {
		ret = processFn(&cargs[2], parg2);
	}

	return ret;
}
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	workbufLen = 3

	// Coalesced wakeups make the worker drain in bursts, so the queue has to
	// absorb a frame's worth of calls before enqueue has to wait.
	workQueueLen = 256
)

type context struct {
	cptr  uintptr
	debug int32

	workAvailable chan struct{}

	// Producers signal only on the idle to awake transition, so a burst of N
	// calls wakes the worker once rather than N times.
	consumerIdle atomic.Bool

	// work is a queue of calls to execute.
	work chan call

	cargs [workbufLen]C.struct_fnargs
	parg  [workbufLen]*C.char

	// Background drop mode (iOS): when true, queued and future GL calls are
	// discarded immediately and any blocked enqueue is unblocked via dropCh.
	// setDropMu serializes SetDropped transitions; execMu brackets C.process so
	// SetDropped(true) never unblocks callers (and their deferred C.free) while
	// C.process is still reading their arguments; dropEpoch lets DoWork discard
	// any call that raced into ctx.work across a drop transition.
	setDropMu sync.Mutex
	execMu    sync.Mutex
	dropMu    sync.Mutex
	dropped   atomic.Bool
	dropEpoch atomic.Uint64
	dropCh    chan struct{}
}

func (ctx *context) WorkAvailable() <-chan struct{} { return ctx.workAvailable }

func (ctx *context) HasWork() bool { return !ctx.dropped.Load() && len(ctx.work) > 0 }

func (ctx *context) SetDropped(drop bool) {
	ctx.setDropMu.Lock()
	defer ctx.setDropMu.Unlock()

	ctx.dropMu.Lock()
	prev := ctx.dropped.Swap(drop)
	if drop == prev {
		ctx.dropMu.Unlock()
		return
	}
	if drop {
		ctx.dropEpoch.Add(1)
		ch := ctx.dropCh
		ctx.dropMu.Unlock()

		// Wait for any in-flight C.process batch from the previous epoch to
		// finish and drain pending calls before closing ch, so callers blocked
		// in enqueue (whose deferred C.free releases C strings) cannot free
		// memory mid-call.
		ctx.execMu.Lock()
		ctx.drainWork()
		ctx.execMu.Unlock()

		close(ch)
		return
	}
	ctx.dropCh = make(chan struct{})
	ctx.dropMu.Unlock()
}

func (ctx *context) drainWork() {
	for {
		select {
		case <-ctx.work:
		default:
			ctx.consumerIdle.Store(true)
			return
		}
	}
}

func (ctx *context) signal() {
	if !ctx.consumerIdle.CompareAndSwap(true, false) {
		return // worker is awake and will drain the queue itself
	}
	select {
	case ctx.workAvailable <- struct{}{}:
	default: // a wakeup is already pending
	}
}

// drained reports whether the queue is empty and the worker may stop. It
// publishes the idle state first, because a call arriving while the worker is
// still awake is not signalled by its producer and has to be caught here.
func (ctx *context) drained() bool {
	ctx.consumerIdle.Store(true)
	return len(ctx.work) == 0
}

type context3 struct {
	*context
}

// NewContext creates a cgo OpenGL context.
//
// See the Worker interface for more details on how it is used.
func NewContext() (Context, Worker) {
	glctx := &context{
		workAvailable: make(chan struct{}, 1),
		work:          make(chan call, workQueueLen),
		dropCh:        make(chan struct{}),
	}
	glctx.consumerIdle.Store(true)
	if C.GLES_VERSION == "GL_ES_2_0" {
		return glctx, glctx
	}
	return context3{glctx}, glctx
}

// Version returns a GL ES version string, either "GL_ES_2_0" or "GL_ES_3_0".
// Future versions of the gl package may return "GL_ES_3_1".
func Version() string {
	return C.GLES_VERSION
}

func (ctx *context) enqueue(c call) uintptr {
	ctx.dropMu.Lock()
	if ctx.dropped.Load() {
		ctx.dropMu.Unlock()
		return 0
	}
	dropCh := ctx.dropCh
	epoch := ctx.dropEpoch.Load()
	ctx.dropMu.Unlock()

	c.epoch = epoch
	if c.blocking {
		c.ret = make(chan uintptr, 1)
	}

	select {
	case ctx.work <- c:
	case <-dropCh:
		return 0
	}
	ctx.signal()

	if c.blocking {
		select {
		case ret := <-c.ret:
			return ret
		case <-dropCh:
			return 0
		}
	}
	return 0
}

func (ctx *context) DoWork() {
	if ctx.dropped.Load() {
		return
	}
	queue := make([]call, 0, workbufLen)
	for {
		if ctx.dropped.Load() {
			return
		}
		var ok bool
		queue, ok = ctx.nextBatch(queue[:0])
		if !ok {
			return
		}
		ctx.execBatch(queue)
	}
}

func (ctx *context) nextBatch(queue []call) ([]call, bool) {
	for len(queue) == 0 {
		select {
		case w := <-ctx.work:
			if w.epoch != ctx.dropEpoch.Load() {
				continue
			}
			queue = append(queue, w)
		default:
			if ctx.drained() || ctx.dropped.Load() {
				return queue, false
			}
		}
	}
	batchEpoch := queue[0].epoch
	for len(queue) < cap(queue) && !queue[len(queue)-1].blocking {
		select {
		case w := <-ctx.work:
			curEpoch := ctx.dropEpoch.Load()
			if w.epoch != curEpoch {
				continue
			}
			if w.epoch != batchEpoch {
				queue = append(queue[:0], w)
				batchEpoch = w.epoch
				continue
			}
			queue = append(queue, w)
		default:
			return queue, true
		}
	}
	return queue, true
}

func (ctx *context) execBatch(queue []call) {
	batchEpoch := queue[0].epoch
	last := queue[len(queue)-1]

	ctx.execMu.Lock()
	if ctx.dropped.Load() || batchEpoch != ctx.dropEpoch.Load() {
		ctx.execMu.Unlock()
		return
	}
	for i, q := range queue {
		ctx.cargs[i] = *(*C.struct_fnargs)(unsafe.Pointer(&q.args))
		ctx.parg[i] = (*C.char)(q.parg)
	}
	ret := C.process(&ctx.cargs[0], ctx.parg[0], ctx.parg[1], ctx.parg[2], C.int(len(queue)))
	clear(ctx.parg[:])
	ctx.execMu.Unlock()

	if last.blocking && last.ret != nil {
		last.ret <- uintptr(ret)
	}
}

// If C.GLint is not int32, one of these will cause a division by zero compile error.
const (
	_ = 1 / int(unsafe.Sizeof(C.GLint(0))/unsafe.Sizeof(int32(0)))
	_ = 1 / int(unsafe.Sizeof(int32(0))/unsafe.Sizeof(C.GLint(0)))
)

// cString creates C string off the Go heap.
// ret is a *char.
func (ctx *context) cString(str string) (uintptr, func()) {
	ptr := unsafe.Pointer(C.CString(str))
	return uintptr(ptr), func() { C.free(ptr) }
}

// cString creates a pointer to a C string off the Go heap.
// ret is a **char.
func (ctx *context) cStringPtr(str string) (uintptr, func()) {
	s, free := ctx.cString(str)
	ptr := C.malloc(C.size_t(unsafe.Sizeof((*int)(nil))))
	*(*uintptr)(ptr) = s
	return uintptr(ptr), func() {
		free()
		C.free(ptr)
	}
}

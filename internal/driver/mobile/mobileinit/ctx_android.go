// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mobileinit

/*
#include <jni.h>
#include <stdlib.h>
#include <string.h>

static char* lockJNI(JavaVM *vm, uintptr_t* envp, int* attachedp) {
	JNIEnv* env;

	if (vm == NULL) {
		return "no current JVM";
	}

	*attachedp = 0;
	switch ((*vm)->GetEnv(vm, (void**)&env, JNI_VERSION_1_6)) {
	case JNI_OK:
		break;
	case JNI_EDETACHED:
		if ((*vm)->AttachCurrentThread(vm, &env, 0) != 0) {
			return "cannot attach to JVM";
		}
		*attachedp = 1;
		break;
	case JNI_EVERSION:
		return "bad JNI version";
	default:
		return "unknown JNI error from GetEnv";
	}

	*envp = (uintptr_t)env;
	return NULL;
}

// checkException clears a pending Java exception and returns its description as a
// malloc'd string for the caller to free, or NULL when there was none.
static char* checkException(uintptr_t jnienv) {
	jthrowable exc;
	JNIEnv* env = (JNIEnv*)jnienv;

	if (!(*env)->ExceptionCheck(env)) {
		return NULL;
	}

	exc = (*env)->ExceptionOccurred(env);
	(*env)->ExceptionClear(env);

	// GetStringUTFChars memory belongs to the JVM: it is copied and released, never
	// freed. Each step can fail with an exception of its own, which is cleared too.
	char* msg = NULL;
	jclass clazz = (*env)->FindClass(env, "java/lang/Throwable");
	jmethodID toString = clazz == NULL ? NULL : (*env)->GetMethodID(env, clazz, "toString", "()Ljava/lang/String;");
	jstring msgStr = toString == NULL ? NULL : (jstring)(*env)->CallObjectMethod(env, exc, toString);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
	} else if (msgStr != NULL) {
		const char* chars = (*env)->GetStringUTFChars(env, msgStr, NULL);
		if (chars != NULL) {
			msg = strdup(chars);
			(*env)->ReleaseStringUTFChars(env, msgStr, chars);
		} else {
			(*env)->ExceptionClear(env);
		}
	}
	if (msgStr != NULL) {
		(*env)->DeleteLocalRef(env, msgStr);
	}
	if (clazz != NULL) {
		(*env)->DeleteLocalRef(env, clazz);
	}
	(*env)->DeleteLocalRef(env, exc);

	if (msg == NULL) {
		msg = strdup("Java exception");
	}
	return msg;
}

static void unlockJNI(JavaVM *vm) {
	(*vm)->DetachCurrentThread(vm);
}

static void deletePrevCtx(JNIEnv* env,jobject ctx){
    if (ctx == NULL) { return; }
    (*env)->DeleteGlobalRef(env, ctx);
}

static int isSameObject(JNIEnv* env, jobject a, jobject b) {
    return (*env)->IsSameObject(env, a, b) == JNI_TRUE;
}
*/
import "C"

import (
	"errors"
	"runtime"
	"unsafe"
)

// currentVM is stored to initialize other cgo packages.
//
// As all the Go packages in a program form a single shared library,
// there can only be one JNI_OnLoad function for initialization. In
// OpenJDK there is JNI_GetCreatedJavaVMs, but this is not available
// on android.
var currentVM *C.JavaVM

// currentCtx is Android's android.context.Context. May be NULL.
var currentCtx C.jobject

// SetCurrentContext populates the global Context object with the specified
// current JavaVM instance (vm) and android.context.Context object (ctx).
// The android.context.Context object must be a global reference, which
// SetCurrentContext takes ownership of.
func SetCurrentContext(vm unsafe.Pointer, ctx uintptr) {
	currentVM = (*C.JavaVM)(vm)
	next := C.jobject(ctx)
	prev := currentCtx
	if prev == 0 || prev == next { // cgo makes JNI references uintptr
		currentCtx = next
		return
	}
	RunOnJVM(func(vm, jniEnv, _ uintptr) error {
		env := (*C.JNIEnv)(unsafe.Pointer(jniEnv))
		if C.isSameObject(env, prev, next) != 0 {
			// Every resume of the activity passes a new reference to it: keep the one
			// that a RunOnJVM on another goroutine may be using right now, as using a
			// deleted global reference aborts the process.
			C.deletePrevCtx(env, next)
			return nil
		}
		currentCtx = next
		C.deletePrevCtx(env, prev)
		return nil
	})
}

// HasContext reports whether the JavaVM context has been registered yet.
func HasContext() bool {
	return currentVM != nil
}

// RunOnJVM runs fn on a new goroutine locked to an OS thread with a JNIEnv.
//
// RunOnJVM blocks until the call to fn is complete. Any Java
// exception or failure to attach to the JVM is returned as an error.
//
// The function fn takes vm, the current JavaVM*,
// env, the current JNIEnv*, and
// ctx, a jobject representing the global android.context.Context.
func RunOnJVM(fn func(vm, env, ctx uintptr) error) error {
	errch := make(chan error)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		env := C.uintptr_t(0)
		attached := C.int(0)
		if errStr := C.lockJNI(currentVM, &env, &attached); errStr != nil {
			errch <- errors.New(C.GoString(errStr))
			return
		}
		if attached != 0 {
			defer C.unlockJNI(currentVM)
		}

		vm := uintptr(unsafe.Pointer(currentVM))
		err := fn(vm, uintptr(env), uintptr(currentCtx))

		// Clear an exception fn left pending even when it failed: on a thread that
		// stays attached the next JNI call would abort the process.
		if exc := C.checkException(env); exc != nil {
			if err == nil {
				err = errors.New(C.GoString(exc))
			}
			C.free(unsafe.Pointer(exc))
		}
		errch <- err
	}()
	return <-errch
}

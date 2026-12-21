// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build android

#include <android/log.h>
#include <android/window.h>
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
#include "_cgo_export.h"

#define LOG_INFO(...) __android_log_print(ANDROID_LOG_INFO, "Fyne", __VA_ARGS__)
#define LOG_FATAL(...) __android_log_print(ANDROID_LOG_FATAL, "Fyne", __VA_ARGS__)

static jclass current_class;

static jclass find_class(JNIEnv *env, const char *class_name) {
	jclass clazz = (*env)->FindClass(env, class_name);
	if (clazz == NULL) {
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot find %s", class_name);
		return NULL;
	}
	return clazz;
}

static jmethodID find_method(JNIEnv *env, jclass clazz, const char *name, const char *sig) {
	jmethodID m = (*env)->GetMethodID(env, clazz, name, sig);
	if (m == 0) {
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot find method %s %s", name, sig);
		return 0;
	}
	return m;
}

static jmethodID find_static_method(JNIEnv *env, jclass clazz, const char *name, const char *sig) {
	jmethodID m = (*env)->GetStaticMethodID(env, clazz, name, sig);
	if (m == 0) {
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot find method %s %s", name, sig);
		return 0;
	}
	return m;
}

static jmethodID key_rune_method;
static jmethodID show_keyboard_method;
static jmethodID hide_keyboard_method;
static jmethodID show_file_open_method;
static jmethodID show_file_save_method;
static jmethodID finish_method;

jint JNI_OnLoad(JavaVM* vm, void* reserved) {
	JNIEnv* env;
	if ((*vm)->GetEnv(vm, (void**)&env, JNI_VERSION_1_6) != JNI_OK) {
		return -1;
	}

	return JNI_VERSION_1_6;
}

static int main_running = 0;

// setenv_from_jstring sets the environment variable name to str, a Java call result.
static void setenv_from_jstring(JNIEnv *env, const char *name, jstring str) {
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		str = NULL;
	}
	if (str == NULL) {
		LOG_INFO("cannot read %s", name);
		return;
	}
	const char *value = (*env)->GetStringUTFChars(env, str, NULL);
	if (value == NULL) {
		(*env)->ExceptionClear(env);
		return;
	}
	if (setenv(name, value, 1) != 0) {
		LOG_INFO("setenv(\"%s\", \"%s\", 1) failed: %d", name, value, errno);
	}
	(*env)->ReleaseStringUTFChars(env, str, value);
}

// ensure we refresh context on resume in case something has changed...
void onResume(ANativeActivity *activity) {
	JNIEnv* env = activity->env;
	setCurrentContext(activity->vm, (*env)->NewGlobalRef(env, activity->clazz));
}

void onStart(ANativeActivity *activity) {}
void onPause(ANativeActivity *activity) {}
void onStop(ANativeActivity *activity) {}

// The activity whose window setKeepScreenOn changes. It is cleared in onDestroy as
// the activity is freed after it, while setKeepScreenOn runs on any thread.
static pthread_mutex_t activity_lock = PTHREAD_MUTEX_INITIALIZER;
static ANativeActivity *current_activity = NULL;
static bool keep_screen_on = false;

static void set_keep_screen_on(ANativeActivity *activity, bool on) {
	if (on) {
		ANativeActivity_setWindowFlags(activity, AWINDOW_FLAG_KEEP_SCREEN_ON, 0);
	} else {
		ANativeActivity_setWindowFlags(activity, 0, AWINDOW_FLAG_KEEP_SCREEN_ON);
	}
}

// setKeepScreenOn adds or clears FLAG_KEEP_SCREEN_ON on the window of the current
// activity and of those created later. Window flags may only change on the UI thread
// (CalledFromWrongThreadException otherwise): ANativeActivity_setWindowFlags can be
// called from any thread and hands the change to it.
void setKeepScreenOn(bool on) {
	pthread_mutex_lock(&activity_lock);
	keep_screen_on = on;
	if (current_activity != NULL) {
		set_keep_screen_on(current_activity, on);
	}
	pthread_mutex_unlock(&activity_lock);
}

static void onDestroyActivity(ANativeActivity *activity) {
	pthread_mutex_lock(&activity_lock);
	if (current_activity == activity) {
		current_activity = NULL;
	}
	pthread_mutex_unlock(&activity_lock);
	onDestroy(activity);
}

// Entry point from our subclassed NativeActivity.
//
// By here, the Go runtime has been initialized (as we are running in
// -buildmode=c-shared) but the first time it is called, Go's main.main
// hasn't been called yet.
//
// The Activity may be created and destroyed multiple times throughout
// the life of a single process. Each time, onCreate is called.
void ANativeActivity_onCreate(ANativeActivity *activity, void* savedState, size_t savedStateSize) {
	if (!main_running) {
		JNIEnv* env = activity->env;

		// Note that activity->clazz is mis-named.
		current_class = (*env)->GetObjectClass(env, activity->clazz);
		current_class = (*env)->NewGlobalRef(env, current_class);
		key_rune_method = find_static_method(env, current_class, "getRune", "(III)I");
		show_keyboard_method = find_static_method(env, current_class, "showKeyboard", "(I)V");
		hide_keyboard_method = find_static_method(env, current_class, "hideKeyboard", "()V");
		show_file_open_method = find_static_method(env, current_class, "showFileOpen", "(Ljava/lang/String;Z)V");
		show_file_save_method = find_static_method(env, current_class, "showFileSave", "(Ljava/lang/String;Ljava/lang/String;)V");
		finish_method = find_method(env, current_class, "finishActivity", "()V");

		setCurrentContext(activity->vm, (*env)->NewGlobalRef(env, activity->clazz));

		// Set FILESDIR. A failed lookup (a method stripped by a shrinker) or call is
		// logged and skipped: a JNI call with a NULL method or object aborts.
		jmethodID getfilesdir = find_method(env, current_class, "getFilesDir", "()Ljava/io/File;");
		jobject filesdirfile = NULL;
		if (getfilesdir != 0) {
			filesdirfile = (jobject)(*env)->CallObjectMethod(env, activity->clazz, getfilesdir, NULL);
			if ((*env)->ExceptionCheck(env)) {
				(*env)->ExceptionClear(env);
				filesdirfile = NULL;
			}
		}
		jstring jpath = NULL;
		if (filesdirfile != NULL) {
			jclass file_class = (*env)->GetObjectClass(env, filesdirfile);
			jmethodID getabsolutepath = find_method(env, file_class, "getAbsolutePath", "()Ljava/lang/String;");
			if (getabsolutepath != 0) {
				jpath = (jstring)(*env)->CallObjectMethod(env, filesdirfile, getabsolutepath, NULL);
			}
		}
		setenv_from_jstring(env, "FILESDIR", jpath);

		// Set TMPDIR.
		jmethodID gettmpdir = find_method(env, current_class, "getTmpdir", "()Ljava/lang/String;");
		jpath = NULL;
		if (gettmpdir != 0) {
			jpath = (jstring)(*env)->CallObjectMethod(env, activity->clazz, gettmpdir, NULL);
		}
		setenv_from_jstring(env, "TMPDIR", jpath);

		// Call the Go main.main.
		uintptr_t mainPC = (uintptr_t)dlsym(RTLD_DEFAULT, "main.main");
		if (!mainPC) {
			LOG_FATAL("missing main.main");
		}
		callMain(mainPC);
		main_running = 1;
	}

	// These functions match the methods on Activity, described at
	// http://developer.android.com/reference/android/app/Activity.html
	//
	// Note that onNativeWindowResized is not called on resize. Avoid it.
	// https://code.google.com/p/android/issues/detail?id=180645
	activity->callbacks->onStart = onStart;
	activity->callbacks->onResume = onResume;
	activity->callbacks->onSaveInstanceState = onSaveInstanceState;
	activity->callbacks->onPause = onPause;
	activity->callbacks->onStop = onStop;
	activity->callbacks->onDestroy = onDestroyActivity;
	activity->callbacks->onWindowFocusChanged = onWindowFocusChanged;
	activity->callbacks->onNativeWindowCreated = onNativeWindowCreated;
	activity->callbacks->onNativeWindowRedrawNeeded = onNativeWindowRedrawNeeded;
	activity->callbacks->onNativeWindowDestroyed = onNativeWindowDestroyed;
	activity->callbacks->onInputQueueCreated = onInputQueueCreated;
	activity->callbacks->onInputQueueDestroyed = onInputQueueDestroyed;
	activity->callbacks->onConfigurationChanged = onConfigurationChanged;
	activity->callbacks->onLowMemory = onLowMemory;

	pthread_mutex_lock(&activity_lock);
	current_activity = activity;
	if (keep_screen_on) { // a new activity has a new window
		set_keep_screen_on(activity, true);
	}
	pthread_mutex_unlock(&activity_lock);

	onCreate(activity);
}

// TODO(crawshaw): Test configuration on more devices.
static const EGLint RGBA_8888[] = {
	EGL_RENDERABLE_TYPE, EGL_OPENGL_ES2_BIT,
	EGL_SURFACE_TYPE, EGL_WINDOW_BIT,
	EGL_BLUE_SIZE, 8,
	EGL_GREEN_SIZE, 8,
	EGL_RED_SIZE, 8,
	EGL_ALPHA_SIZE, 8,
	EGL_DEPTH_SIZE, 16,
	EGL_CONFIG_CAVEAT, EGL_NONE,
	EGL_NONE
};

EGLDisplay display = NULL;
EGLSurface surface = NULL;
EGLContext context = NULL;

static char* initEGLDisplay() {
	display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
	if (!eglInitialize(display, 0, 0)) {
		display = NULL; // initialise again on the next attempt
		return "EGL initialize failed";
	}
	return NULL;
}

char* createEGLSurface(ANativeWindow* window) {
	char* err;
	EGLint numConfigs, format;
	EGLConfig config;

	if (display == 0) {
		if ((err = initEGLDisplay()) != NULL) {
			return err;
		}
	}

	if (!eglChooseConfig(display, RGBA_8888, &config, 1, &numConfigs)) {
		return "EGL choose RGBA_8888 config failed";
	}
	if (numConfigs <= 0) {
		return "EGL no config found";
	}

	eglGetConfigAttrib(display, config, EGL_NATIVE_VISUAL_ID, &format);
	if (ANativeWindow_setBuffersGeometry(window, 0, 0, format) != 0) {
		return "EGL set buffers geometry failed";
	}

	surface = eglCreateWindowSurface(display, config, window, NULL);
	if (surface == EGL_NO_SURFACE) {
		return "EGL create surface failed";
	}

    if (context == NULL) {
        const EGLint contextAttribs[] = { EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE };
        context = eglCreateContext(display, config, EGL_NO_CONTEXT, contextAttribs);
        if (context == EGL_NO_CONTEXT) {
            context = NULL;
            return "EGL create context failed";
        }
    }

	if (eglMakeCurrent(display, surface, surface, context) == EGL_FALSE) {
		return "eglMakeCurrent failed";
	}
	return NULL;
}

char* destroyEGLSurface() {
	if (!eglDestroySurface(display, surface)) {
		return "EGL destroy surface failed";
	}
	return NULL;
}

// destroyEGLContext lets the context go with the surface after EGL_CONTEXT_LOST: a
// power management event took every GL object, and EGL requires the lost context be
// destroyed. The next createEGLSurface makes a new one.
void destroyEGLContext() {
	if (display != NULL) {
		eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
		if (surface != NULL) {
			eglDestroySurface(display, surface);
		}
		if (context != NULL) {
			eglDestroyContext(display, context);
		}
	}
	surface = NULL;
	context = NULL;
}

void finish(JNIEnv* env, jobject ctx) {
    if (finish_method == 0) {
        return;
    }
    (*env)->CallVoidMethod(
        env,
        ctx,
        finish_method);
}

int32_t getKeyRune(JNIEnv* env, AInputEvent* e) {
	if (key_rune_method == 0) {
		return -1;
	}
	int32_t rune = (int32_t)(*env)->CallStaticIntMethod(
		env,
		current_class,
		key_rune_method,
		AInputEvent_getDeviceId(e),
		AKeyEvent_getKeyCode(e),
		AKeyEvent_getMetaState(e)
	);
	// This runs on the input queue thread, which stays attached: a pending exception
	// would abort its next JNI call.
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		return -1;
	}
	return rune;
}

void showKeyboard(JNIEnv* env, int keyboardType) {
	if (show_keyboard_method == 0) {
		return;
	}
	(*env)->CallStaticVoidMethod(
		env,
		current_class,
		show_keyboard_method,
		keyboardType
	);
}

void hideKeyboard(JNIEnv* env) {
	if (hide_keyboard_method == 0) {
		return;
	}
	(*env)->CallStaticVoidMethod(
		env,
		current_class,
		hide_keyboard_method
	);
}

// showFileOpen reports whether it could ask for the picker: no result comes otherwise.
int showFileOpen(JNIEnv* env, char* mimes, int multiple) {
    if (show_file_open_method == 0) {
        return 0;
    }
    jstring mimesJString = (*env)->NewStringUTF(env, mimes);
    if (mimesJString == NULL) {
        return 0; // the OutOfMemoryError stays pending for RunOnJVM to report
    }
    (*env)->CallStaticVoidMethod(
		env,
		current_class,
		show_file_open_method,
		mimesJString,
		(jboolean)(multiple != 0)
	);
    return 1;
}

// showFileSave reports whether it could ask for the picker: no result comes otherwise.
int showFileSave(JNIEnv* env, char* mimes, char* filename) {
    if (show_file_save_method == 0) {
        return 0;
    }
    jstring mimesJString = (*env)->NewStringUTF(env, mimes);
    jstring filenameJString = mimesJString == NULL ? NULL : (*env)->NewStringUTF(env, filename);
    if (filenameJString == NULL) {
        return 0; // the OutOfMemoryError stays pending for RunOnJVM to report
    }
    (*env)->CallStaticVoidMethod(
		env,
		current_class,
		show_file_save_method,
		mimesJString,
		filenameJString
	);
    return 1;
}

void Java_org_golang_app_GoNativeActivity_filePickerReturned(JNIEnv *env, jclass clazz, jstring str) {
    const char* cstr = str == NULL ? NULL : (*env)->GetStringUTFChars(env, str, JNI_FALSE);
    if (cstr == NULL) {
        (*env)->ExceptionClear(env);
        filePickerReturned(""); // report a cancelled pick rather than none
        return;
    }
	filePickerReturned((char*)cstr);
	(*env)->ReleaseStringUTFChars(env, str, cstr);
}

void Java_org_golang_app_GoNativeActivity_urlOpened(JNIEnv *env, jclass clazz, jstring str) {
	const char* cstr = (*env)->GetStringUTFChars(env, str, JNI_FALSE);
	urlOpened((char*)cstr);
	(*env)->ReleaseStringUTFChars(env, str, cstr);
}

void Java_org_golang_app_GoNativeActivity_insetsChanged(JNIEnv *env, jclass clazz, int top, int bottom, int left, int right) {
    insetsChanged(top, bottom, left, right);
}

void Java_org_golang_app_GoNativeActivity_keyboardTyped(JNIEnv *env, jclass clazz, jstring str) {
    const char* cstr = str == NULL ? NULL : (*env)->GetStringUTFChars(env, str, JNI_FALSE);
    if (cstr == NULL) {
        (*env)->ExceptionClear(env);
        return;
    }
	keyboardTyped((char*)cstr);
	(*env)->ReleaseStringUTFChars(env, str, cstr);
}

void Java_org_golang_app_GoNativeActivity_keyboardDelete(JNIEnv *env, jclass clazz) {
    keyboardDelete();
}

void Java_org_golang_app_GoNativeActivity_backPressed(JNIEnv *env, jclass clazz) {
    onBackPressed();
}

void Java_org_golang_app_GoNativeActivity_setDarkMode(JNIEnv *env, jclass clazz, jboolean dark) {
    setDarkMode((bool)dark);
}

//go:build android

#include <android/log.h>
#include <dirent.h>
#include <jni.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>

#define LOG_FATAL(...) __android_log_print(ANDROID_LOG_FATAL, "Fyne", __VA_ARGS__)

// clear_exception clears a pending Java exception and reports whether there was one.
// Any JNI call other than a release or a delete made with an exception pending aborts
// the process, so every Java call that can throw (a content provider can throw
// SecurityException, FileNotFoundException, IllegalArgumentException...) is followed
// by this before the next JNI call.
static bool clear_exception(JNIEnv *env) {
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		return true;
	}
	return false;
}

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
	if (clazz == NULL) {
		return 0;
	}
	jmethodID m = (*env)->GetMethodID(env, clazz, name, sig);
	if (m == 0) {
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot find method %s %s", name, sig);
		return 0;
	}
	return m;
}

static jmethodID find_static_method(JNIEnv *env, jclass clazz, const char *name, const char *sig) {
	if (clazz == NULL) {
		return 0;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, clazz, name, sig);
	if (m == 0) {
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot find method %s %s", name, sig);
		return 0;
	}
	return m;
}

// getString is a malloc'd copy of str for the caller to free, or NULL when str is NULL.
const char* getString(uintptr_t jni_env, uintptr_t ctx, jstring str) {
	JNIEnv *env = (JNIEnv*)jni_env;
	if (str == NULL) {
		return NULL;
	}

	const char *chars = (*env)->GetStringUTFChars(env, str, NULL);
	if (chars == NULL) { // out of memory, with an OutOfMemoryError pending
		clear_exception(env);
		return NULL;
	}

	const char *copy = strdup(chars);
	(*env)->ReleaseStringUTFChars(env, str, chars);
	return copy;
}

// parseURI is the android.net.Uri of uriCstr, or NULL (with no exception pending) if it
// cannot be made.
jobject parseURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;

	jstring uriStr = (*env)->NewStringUTF(env, uriCstr);
	if (uriStr == NULL) {
		clear_exception(env);
		return NULL;
	}
	jclass uriClass = find_class(env, "android/net/Uri");
	jmethodID parse = find_static_method(env, uriClass, "parse", "(Ljava/lang/String;)Landroid/net/Uri;");
	if (parse == NULL) {
		return NULL;
	}

	jobject uri = (jobject)(*env)->CallStaticObjectMethod(env, uriClass, parse, uriStr);
	if (clear_exception(env)) {
		return NULL;
	}
	return uri;
}

// clipboard

jobject getClipboard(uintptr_t jni_env, uintptr_t ctx) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass ctxClass = (*env)->GetObjectClass(env, (jobject)ctx);
	jmethodID getSystemService = find_method(env, ctxClass, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;");

	jstring service = (*env)->NewStringUTF(env, "clipboard");
	jobject ret = (*env)->CallObjectMethod(env, (jobject)ctx, getSystemService, service);
	jthrowable err = (*env)->ExceptionOccurred(env);

	if (err != NULL) {
		LOG_FATAL("cannot lookup clipboard");
		(*env)->ExceptionClear(env);
		return NULL;
	}
	return ret;
}

const char *getClipboardContent(uintptr_t java_vm, uintptr_t jni_env, uintptr_t ctx) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject mgr = getClipboard(jni_env, ctx);
	if (mgr == NULL) {
		return NULL;
	}

	jclass mgrClass = (*env)->GetObjectClass(env, mgr);
	jmethodID getText = find_method(env, mgrClass, "getText", "()Ljava/lang/CharSequence;");
	if (getText == NULL) {
		return NULL;
	}

	jobject content = (jstring)(*env)->CallObjectMethod(env, mgr, getText);
	if (clear_exception(env) || content == NULL) {
		return NULL;
	}

	jclass clzCharSequence = (*env)->GetObjectClass(env, content);
	jmethodID toString = find_method(env, clzCharSequence, "toString", "()Ljava/lang/String;");
	if (toString == NULL) {
		return NULL;
	}
	jobject s = (*env)->CallObjectMethod(env, content, toString);
	if (clear_exception(env)) {
		return NULL;
	}

	return getString(jni_env, ctx, s);
}

void setClipboardContent(uintptr_t java_vm, uintptr_t jni_env, uintptr_t ctx, char *content) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject mgr = getClipboard(jni_env, ctx);
	if (mgr == NULL) {
		return;
	}

	jclass mgrClass = (*env)->GetObjectClass(env, mgr);
	jmethodID setText = find_method(env, mgrClass, "setText", "(Ljava/lang/CharSequence;)V");

	jstring str = (*env)->NewStringUTF(env, content);
	(*env)->CallVoidMethod(env, mgr, setText, str);
}

// file handling

jobject getContentResolver(uintptr_t jni_env, uintptr_t ctx) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass ctxClass = (*env)->GetObjectClass(env, (jobject)ctx);
	jmethodID getContentResolver = find_method(env, ctxClass, "getContentResolver", "()Landroid/content/ContentResolver;");
	if (getContentResolver == NULL) {
		return NULL;
	}

	jobject resolver = (jobject)(*env)->CallObjectMethod(env, (jobject)ctx, getContentResolver);
	if (clear_exception(env)) {
		return NULL;
	}
	return resolver;
}

void* openStream(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	if (resolver == NULL) {
		return NULL;
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID openInputStream = find_method(env, resolverClass, "openInputStream", "(Landroid/net/Uri;)Ljava/io/InputStream;");

	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (openInputStream == NULL || uri == NULL) {
		return NULL;
	}
	jobject stream = (jobject)(*env)->CallObjectMethod(env, resolver, openInputStream, uri);
	if (clear_exception(env) || stream == NULL) { // null when the provider crashed
		return NULL;
	}

	return (*env)->NewGlobalRef(env, stream);
}

void* saveStream(uintptr_t jni_env, uintptr_t ctx, char* uriCstr, bool truncate) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	if (resolver == NULL) {
		return NULL;
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID saveOutputStream = find_method(env, resolverClass, "openOutputStream", "(Landroid/net/Uri;Ljava/lang/String;)Ljava/io/OutputStream;");

	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (saveOutputStream == NULL || uri == NULL) {
		return NULL;
	}
	jstring modes = NULL;
	if (truncate) {
		modes = (*env)->NewStringUTF(env, "wt"); // truncate before write
	} else {
		modes = (*env)->NewStringUTF(env, "wa");
	}
	if (modes == NULL) {
		clear_exception(env);
		return NULL;
	}
	// A provider throws when it refuses the mode or the URI (FileNotFoundException, SecurityException).
	jobject stream = (jobject)(*env)->CallObjectMethod(env, resolver, saveOutputStream, uri, modes);
	if (clear_exception(env) || stream == NULL) {
		return NULL;
	}

	return (*env)->NewGlobalRef(env, stream);
}

// readStream reads up to len bytes into a malloc'd buffer and sets total to their
// count, -1 at the end of the stream or -2 when reading failed (an IOException, as
// when a cloud provider loses its connection).
jbyte* readStream(uintptr_t jni_env, uintptr_t ctx, void* stream, int len, int* total) {
	if (stream == NULL) {
		*total = -1;
		return NULL;
	}
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass streamClass = (*env)->GetObjectClass(env, stream);
	jmethodID read = find_method(env, streamClass, "read", "([BII)I");
	if (read == NULL) {
		*total = -2;
		return NULL;
	}

	jbyteArray data = (*env)->NewByteArray(env, len);
	if (data == NULL) {
		clear_exception(env);
		*total = -2;
		return NULL;
	}
	int count = (int)(*env)->CallIntMethod(env, stream, read, data, 0, len);
	if (clear_exception(env)) {
		(*env)->DeleteLocalRef(env, data);
		*total = -2;
		return NULL;
	}
	*total = count;

	if (count <= 0) {
		(*env)->DeleteLocalRef(env, data);
		return NULL;
	}

	jbyte* bytes = (jbyte*)malloc(sizeof(jbyte)*count);
	if (bytes == NULL) {
		(*env)->DeleteLocalRef(env, data);
		*total = -2;
		return NULL;
	}
	(*env)->GetByteArrayRegion(env, data, 0, count, bytes);
	(*env)->DeleteLocalRef(env, data);
	return bytes;
}

void writeStream(uintptr_t jni_env, uintptr_t ctx, void* stream, jbyte* buf, int len) {
	if (stream == NULL) {
		if (buf != NULL) {
			free(buf);
		}
		return;
	}
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass streamClass = (*env)->GetObjectClass(env, stream);
	jmethodID write = find_method(env, streamClass, "write", "([BII)V");

	jbyteArray data = write == NULL ? NULL : (*env)->NewByteArray(env, len);
	if (data == NULL) {
		free(buf);
		return; // an OutOfMemoryError stays pending for RunOnJVM to report
	}
	(*env)->SetByteArrayRegion(env, data, 0, len, buf);

	// An IOException stays pending for RunOnJVM to report: no JNI call follows.
	(*env)->CallVoidMethod(env, stream, write, data, 0, len);
	(*env)->DeleteLocalRef(env, data);

	free(buf);
}

void closeStream(uintptr_t jni_env, uintptr_t ctx, void* stream) {
	if (stream == NULL) {
		return;
	}
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass streamClass = (*env)->GetObjectClass(env, stream);
	jmethodID close = find_method(env, streamClass, "close", "()V");
	if (close != NULL) {
		// An IOException stays pending for RunOnJVM to report: DeleteGlobalRef is safe with it.
		(*env)->CallVoidMethod(env, stream, close);
	}

	(*env)->DeleteGlobalRef(env, stream);
}

bool hasPrefix(char* string, char* prefix) {
	size_t lp = strlen(prefix);
	size_t ls = strlen(string);
	if (ls < lp) {
		return false;
	}
	return memcmp(prefix, string, lp) == 0;
}

bool isTreeURI(JNIEnv *env, jclass contractClass, jobject uri) {
	jmethodID isTree = find_static_method(env, contractClass, "isTreeUri", "(Landroid/net/Uri;)Z");
	if (isTree == NULL) {
		return false;
	}
	jboolean tree = (*env)->CallStaticBooleanMethod(env, contractClass, isTree, uri);
	return !clear_exception(env) && tree == JNI_TRUE;
}

bool isDocumentURI(JNIEnv *env, uintptr_t ctx, jclass contractClass, jobject uri) {
	jmethodID isDocument = find_static_method(env, contractClass, "isDocumentUri", "(Landroid/content/Context;Landroid/net/Uri;)Z");
	if (isDocument == NULL) {
		return false;
	}
	jboolean result = (*env)->CallStaticBooleanMethod(env, contractClass, isDocument, ctx, uri);
	return !clear_exception(env) && result == JNI_TRUE;
}

bool canListContentURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (resolver == NULL || uri == NULL) {
		return false;
	}

	jclass contractClass = find_class(env, "android/provider/DocumentsContract");
	if (contractClass == NULL) { // API 19
		return false;
	}

	bool tree = isTreeURI(env, contractClass, uri);
	bool document = isDocumentURI(env, ctx, contractClass, uri);
	if (tree && !document) {
		jmethodID getDoc = find_static_method(env, contractClass, "getTreeDocumentId", "(Landroid/net/Uri;)Ljava/lang/String;");
		if (getDoc == NULL) { // API 21
			return false;
		}
		jstring docID = (jobject)(*env)->CallStaticObjectMethod(env, contractClass, getDoc, uri);
		if (clear_exception(env) || docID == NULL) { // IllegalArgumentException for a URI of another provider
			return false;
		}

		jmethodID getTree = find_static_method(env, contractClass, "buildDocumentUriUsingTree", "(Landroid/net/Uri;Ljava/lang/String;)Landroid/net/Uri;");
		if (getTree == NULL) {
			return false;
		}
		uri = (jobject)(*env)->CallStaticObjectMethod(env, contractClass, getTree, uri, docID);
		if (clear_exception(env) || uri == NULL) {
			return false;
		}
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID getType = find_method(env, resolverClass, "getType", "(Landroid/net/Uri;)Ljava/lang/String;");
	if (getType == NULL) {
		return false;
	}
	jstring type = (jstring)(*env)->CallObjectMethod(env, resolver, getType, uri);
	if (clear_exception(env) || type == NULL) {
		return false;
	}

	const char *str = getString(jni_env, ctx, type);
	if (str == NULL) {
		return false;
	}
	bool dir = strcmp(str, "vnd.android.document/directory") == 0;
	free((void*)str);
	return dir;
}

bool canListFileURI(char* uriCstr) {
	// Get file path from URI
	size_t length = strlen(uriCstr)-7;// -7 for 'file://'
	char* path = malloc(sizeof(char)*(length+1));// +1 for '\0'
	memcpy(path, &uriCstr[7], length);
	path[length] = '\0';

	// Stat path to determine if it points to a directory
	struct stat statbuf;
	int result = stat(path, &statbuf);

	free(path);

	return (result == 0) && S_ISDIR(statbuf.st_mode);
}

bool canListURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	if (hasPrefix(uriCstr, "file://")) {
		return canListFileURI(uriCstr);
	} else if (hasPrefix(uriCstr, "content://")) {
		return canListContentURI(jni_env, ctx, uriCstr);
	}
	LOG_FATAL("Unrecognized scheme: %s", uriCstr);
	return false;
}

bool createListableFileURI(char* uriCstr) {
	// Get file path from URI
	size_t length = strlen(uriCstr)-7;// -7 for 'file://'
	char* path = malloc(sizeof(char)*(length+1));// +1 for '\0'
	memcpy(path, &uriCstr[7], length);
	path[length] = '\0';

	int result = mkdir(path, S_IRWXU);
	free(path);

	return result == 0;
}

bool createListableURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	if (hasPrefix(uriCstr, "file://")) {
		return createListableFileURI(uriCstr);
	}
	LOG_FATAL("Cannot create directory for scheme: %s", uriCstr);
	return false;
}

// contentURIGetFileName is OpenableColumns.DISPLAY_NAME of a content URI as a malloc'd
// string for the caller to free, or NULL when the provider does not give one.
const char* contentURIGetFileName(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (resolver == NULL || uri == NULL) {
		return NULL;
	}

	jclass stringClass = find_class(env, "java/lang/String");
	jstring column = (*env)->NewStringUTF(env, "_display_name");
	jobjectArray project = column == NULL ? NULL : (*env)->NewObjectArray(env, 1, stringClass, column);
	if (project == NULL) {
		clear_exception(env);
		return NULL;
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID query = find_method(env, resolverClass, "query", "(Landroid/net/Uri;[Ljava/lang/String;Ljava/lang/String;[Ljava/lang/String;Ljava/lang/String;)Landroid/database/Cursor;");
	if (query == NULL) {
		return NULL;
	}

	jobject cursor = (jobject)(*env)->CallObjectMethod(env, resolver, query, uri, project, NULL, NULL, NULL);
	// A DocumentsProvider returns no cursor on FileNotFoundException, others throw.
	if (clear_exception(env) || cursor == NULL) {
		return NULL;
	}
	jclass cursorClass = (*env)->GetObjectClass(env, cursor);

	jmethodID first = find_method(env, cursorClass, "moveToFirst", "()Z");
	jmethodID get = find_method(env, cursorClass, "getString", "(I)Ljava/lang/String;");
	jmethodID closeCursor = find_method(env, cursorClass, "close", "()V");
	if (first == NULL || get == NULL || closeCursor == NULL) {
		return NULL;
	}

	const char *fname = NULL;
	jboolean found = (*env)->CallBooleanMethod(env, cursor, first);
	if (!clear_exception(env) && found == JNI_TRUE) {
		jstring name = (jstring)(*env)->CallObjectMethod(env, cursor, get, 0);
		if (!clear_exception(env)) {
			fname = getString(jni_env, ctx, name); // NULL when the column is null
		}
	}

	(*env)->CallVoidMethod(env, cursor, closeCursor);
	clear_exception(env);
	return fname;
}

// contentURIGetSize is OpenableColumns.SIZE of a content URI, or -1 when the provider
// does not know it (the column is optional and may be null).
int64_t contentURIGetSize(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (resolver == NULL || uri == NULL) {
		return -1;
	}

	jclass stringClass = find_class(env, "java/lang/String");
	jstring column = (*env)->NewStringUTF(env, "_size");
	jobjectArray project = column == NULL ? NULL : (*env)->NewObjectArray(env, 1, stringClass, column);
	if (project == NULL) {
		clear_exception(env);
		return -1;
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID query = find_method(env, resolverClass, "query", "(Landroid/net/Uri;[Ljava/lang/String;Ljava/lang/String;[Ljava/lang/String;Ljava/lang/String;)Landroid/database/Cursor;");
	if (query == NULL) {
		return -1;
	}

	jobject cursor = (jobject)(*env)->CallObjectMethod(env, resolver, query, uri, project, NULL, NULL, NULL);
	if (clear_exception(env) || cursor == NULL) {
		return -1;
	}
	jclass cursorClass = (*env)->GetObjectClass(env, cursor);
	jmethodID first = find_method(env, cursorClass, "moveToFirst", "()Z");
	jmethodID isNull = find_method(env, cursorClass, "isNull", "(I)Z");
	jmethodID getLong = find_method(env, cursorClass, "getLong", "(I)J");
	jmethodID closeCursor = find_method(env, cursorClass, "close", "()V");
	if (first == NULL || isNull == NULL || getLong == NULL || closeCursor == NULL) {
		return -1;
	}

	int64_t size = -1;
	jboolean found = (*env)->CallBooleanMethod(env, cursor, first);
	if (!clear_exception(env) && found == JNI_TRUE) {
		jboolean null = (*env)->CallBooleanMethod(env, cursor, isNull, 0);
		if (!clear_exception(env) && null != JNI_TRUE) {
			// A provider can hold a size that is no number (NumberFormatException).
			jlong value = (*env)->CallLongMethod(env, cursor, getLong, 0);
			if (!clear_exception(env)) {
				size = (int64_t)value;
			}
		}
	}
	(*env)->CallVoidMethod(env, cursor, closeCursor);
	clear_exception(env);
	return size;
}

char *filePath(char *uriCstr) {
	// Get file path from URI
	size_t length = strlen(uriCstr)-7;// -7 for 'file://'
	char* path = malloc(sizeof(char)*(length+1));// +1 for '\0'
	memcpy(path, &uriCstr[7], length);
	path[length] = '\0';

	return path;
}

bool deleteFileURI(char *uriCstr) {
	char* path = filePath(uriCstr);
	int result = remove(path);

	free(path);

	return result == 0;
}

bool deleteURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	if (!hasPrefix(uriCstr, "file://")) {
	    LOG_FATAL("Cannot delete for scheme: %s", uriCstr);
		return false;
	}

	return deleteFileURI(uriCstr);
}

bool existsFileURI(char* uriCstr) {
	char* path = filePath(uriCstr);

	// Stat path to determine if it points to an existing file
	struct stat statbuf;
	int result = stat(path, &statbuf);

	free(path);

	return result == 0;
}

bool existsURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	if (hasPrefix(uriCstr, "file://")) {
		return existsFileURI(uriCstr);
	}
	LOG_FATAL("Cannot check exists for scheme: %s", uriCstr);
	return false;
}

char* listContentURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jobject resolver = getContentResolver(jni_env, ctx);
	jobject uri = parseURI(jni_env, ctx, uriCstr);
	if (resolver == NULL || uri == NULL) {
		return "ERROR: Cannot parse URI";
	}

	jclass contractClass = find_class(env, "android/provider/DocumentsContract");
	if (contractClass == NULL) { // API 19
		return "ERROR: Cannot list content for URI";
	}

	bool tree = isTreeURI(env, contractClass, uri);
	bool document = isDocumentURI(env, ctx, contractClass, uri);
	char *methodName = "getDocumentId";
	if (tree && !document) {
		methodName = "getTreeDocumentId";
	}
	jmethodID getDoc = find_static_method(env, contractClass, methodName, "(Landroid/net/Uri;)Ljava/lang/String;");
	if (getDoc == NULL) { // API 21
		return "ERROR: Cannot list content for URI";
	}
	jstring docID = (jobject)(*env)->CallStaticObjectMethod(env, contractClass, getDoc, uri);
	if (clear_exception(env) || docID == NULL) { // IllegalArgumentException for a URI of another provider
		return "ERROR: Cannot list content for URI";
	}

	jmethodID getChild = find_static_method(env, contractClass, "buildChildDocumentsUriUsingTree", "(Landroid/net/Uri;Ljava/lang/String;)Landroid/net/Uri;");
	if (getChild == NULL) {
		return "ERROR: Cannot list content for URI";
	}
	jobject childrenUri = (jobject)(*env)->CallStaticObjectMethod(env, contractClass, getChild, uri, docID);
	if (clear_exception(env) || childrenUri == NULL) {
		return "ERROR: Cannot list content for URI";
	}

	jclass stringClass = find_class(env, "java/lang/String");
	jstring column = (*env)->NewStringUTF(env, "document_id");
	jobjectArray project = column == NULL ? NULL : (*env)->NewObjectArray(env, 1, stringClass, column);
	if (project == NULL) {
		clear_exception(env);
		return "ERROR: Cannot list content for URI";
	}

	jclass resolverClass = (*env)->GetObjectClass(env, resolver);
	jmethodID query = find_method(env, resolverClass, "query", "(Landroid/net/Uri;[Ljava/lang/String;Landroid/os/Bundle;Landroid/os/CancellationSignal;)Landroid/database/Cursor;");
	if (query == NULL) { // API 26
		return "ERROR: Cannot list content for URI";
	}

	jobject cursor = (jobject)(*env)->CallObjectMethod(env, resolver, query, childrenUri, project, NULL, NULL);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionDescribe(env);
		(*env)->ExceptionClear(env);
		LOG_FATAL("cannot list content of uri: %s", uriCstr);
		return "ERROR: Cannot list content for URI";
	}
	if (cursor == NULL) {
		return "ERROR: Cannot list content for URI (NULL cursor)";
	}
	jclass cursorClass = (*env)->GetObjectClass(env, cursor);
	jmethodID next = find_method(env, cursorClass, "moveToNext", "()Z");
	jmethodID get = find_method(env, cursorClass, "getString", "(I)Ljava/lang/String;");
	jmethodID closeCursor = find_method(env, cursorClass, "close", "()V");
	jmethodID getChildURI = find_static_method(env, contractClass, "buildDocumentUriUsingTree", "(Landroid/net/Uri;Ljava/lang/String;)Landroid/net/Uri;");
	jclass uriClass = find_class(env, "android/net/Uri");
	jmethodID toString = find_method(env, uriClass, "toString", "()Ljava/lang/String;");
	if (next == NULL || get == NULL || closeCursor == NULL || getChildURI == NULL || toString == NULL) {
		return "ERROR: Cannot list content for URI";
	}

	char *ret = NULL;
	int len = 0;
	while (true) {
		jboolean more = (*env)->CallBooleanMethod(env, cursor, next);
		if (clear_exception(env) || more != JNI_TRUE) {
			break;
		}
		jstring childDocId = (jstring)(*env)->CallObjectMethod(env, cursor, get, 0);
		if (clear_exception(env) || childDocId == NULL) {
			continue;
		}
		jobject childUri = (jobject)(*env)->CallStaticObjectMethod(env, contractClass, getChildURI, uri, childDocId);
		(*env)->DeleteLocalRef(env, childDocId);
		if (clear_exception(env) || childUri == NULL) {
			continue;
		}
		jstring s = (jstring)(*env)->CallObjectMethod(env, childUri, toString);
		(*env)->DeleteLocalRef(env, childUri);
		if (clear_exception(env)) {
			continue;
		}

		const char *uid = getString(jni_env, ctx, s);
		if (s != NULL) {
			// A big folder would overflow the local reference table (512 entries on old Android).
			(*env)->DeleteLocalRef(env, s);
		}
		if (uid == NULL) {
			continue;
		}

		// append
		char *old = ret;
		len = len + strlen(uid) + 1;
		ret = malloc(sizeof(char)*(len+1));
		if (old != NULL) {
			strcpy(ret, old);
			free(old);
		} else {
			ret[0] = '\0';
		}
		strcat(ret, uid);
		strcat(ret, "|");
		free((void*)uid);
	}
	(*env)->CallVoidMethod(env, cursor, closeCursor);
	clear_exception(env);

	if (ret != NULL) {
		ret[len-1] = '\0';
	}
	return ret;
}

char* listFileURI(char* uriCstr) {

	size_t uriLength = strlen(uriCstr);

	// Get file path from URI
	size_t length = uriLength-7;// -7 for 'file://'
	char* path = malloc(sizeof(char)*(length+1));// +1 for '\0'
	memcpy(path, &uriCstr[7], length);
	path[length] = '\0';

	char *ret = NULL;
	DIR *dfd;
	if ((dfd = opendir(path)) != NULL) {
		struct dirent *dp;
		int len = 0;
		while ((dp = readdir(dfd)) != NULL) {
			if (strcmp(dp->d_name, ".") == 0) {
				// Ignore current directory
				continue;
			}
			if (strcmp(dp->d_name, "..") == 0) {
				// Ignore parent directory
				continue;
			}
			// append
			char *old = ret;
			len = len + uriLength + 1 /* / */ + strlen(dp->d_name) + 1 /* | */;
			ret = malloc(sizeof(char)*(len+1));
			if (old != NULL) {
				strcpy(ret, old);
				free(old);
			} else {
				ret[0] = '\0';
			}
			strcat(ret, uriCstr);
			strcat(ret, "/");
			strcat(ret, dp->d_name);
			strcat(ret, "|");
		}
		if (ret != NULL) {
			ret[len-1] = '\0';
		}
	}

	free(path);

	return ret;
}

char* listURI(uintptr_t jni_env, uintptr_t ctx, char* uriCstr) {
	if (hasPrefix(uriCstr, "file://")) {
		return listFileURI(uriCstr);
	} else if (hasPrefix(uriCstr, "content://")) {
		return listContentURI(jni_env, ctx, uriCstr);
	}
	LOG_FATAL("Unrecognized scheme: %s", uriCstr);
	return "ERROR: Unrecognized scheme";
}

void keepScreenOn(uintptr_t jni_env, uintptr_t ctx, bool disabled) {
	JNIEnv *env = (JNIEnv*)jni_env;
	jclass activityClass = find_class(env, "android/app/Activity");
	jmethodID getWindow = find_method(env, activityClass, "getWindow", "()Landroid/view/Window;");

	jobject win = (*env)->CallObjectMethod(env, (jobject)ctx, getWindow);
	jclass windowClass = find_class(env, "android/view/Window");

	jmethodID action = NULL;
	if (disabled) {
	    action = find_method(env, windowClass, "addFlags", "(I)V");
	} else {
	    action = find_method(env, windowClass, "clearFlags", "(I)V");
	}

    jclass paramsClass = find_class(env, "android/view/WindowManager$LayoutParams" );
    jfieldID screenFlagField = (*env)->GetStaticFieldID(env, paramsClass, "FLAG_KEEP_SCREEN_ON", "I" );
    int screenFlag = (*env)->GetStaticIntField(env, paramsClass, screenFlagField);

   	(*env)->CallVoidMethod(env, win, action, screenFlag);
}

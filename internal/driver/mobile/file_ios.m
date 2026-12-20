//go:build ios

#import <Foundation/Foundation.h>

#import <stdbool.h>
#include <stdlib.h>
#include <string.h>

void iosDeletePath(const char* path) {
    if (path == NULL) {
        return;
    }
    @autoreleasepool {
        NSString *pathStr = [NSString stringWithUTF8String:path];
        if (pathStr != nil) {
            [[NSFileManager defaultManager] removeItemAtPath:pathStr error:nil];
        }
    }
}

bool iosExistsPath(const char* path) {
    if (path == NULL) {
        return false;
    }
    @autoreleasepool {
        NSString *pathStr = [NSString stringWithUTF8String:path];
        return pathStr != nil && [[NSFileManager defaultManager] fileExistsAtPath:pathStr];
    }
}

void* iosParseUrl(const char* url) {
    if (url == NULL) {
        return NULL;
    }
    @autoreleasepool {
        NSString *urlStr = [NSString stringWithUTF8String:url];
        NSURL *parsed = urlStr != nil ? [NSURL URLWithString:urlStr] : nil;
        return parsed != nil ? (void *)[parsed retain] : NULL;
    }
}

void iosReleaseObj(void* obj) {
    if (obj == NULL) {
        return;
    }
    @autoreleasepool {
        [(id)obj release];
    }
}

bool iosCanReadURL(void* urlPtr) {
    if (urlPtr == NULL) {
        return false;
    }
    @autoreleasepool {
        NSURL* url = (NSURL*)urlPtr;
        return [url checkResourceIsReachableAndReturnError:nil];
    }
}

void* iosReadFromURL(void* urlPtr, int* len) {
    if (urlPtr == NULL || len == NULL) {
        if (len != NULL) {
            *len = -1;
        }
        return NULL;
    }
    @autoreleasepool {
        NSURL* url = (NSURL*)urlPtr;
        NSData* data = [NSData dataWithContentsOfURL:url];
        if (data == nil) {
            *len = -1;
            return NULL;
        }
        NSUInteger n = data.length;
        *len = (int)n;
        if (n == 0) {
            return NULL;
        }
        void *buf = malloc(n);
        if (buf == NULL) {
            *len = -1;
            return NULL;
        }
        memcpy(buf, data.bytes, n);
        return buf;
    }
}

void* iosOpenFileWriter(void* urlPtr, bool truncate) {
    if (urlPtr == NULL) {
        return NULL;
    }
    @autoreleasepool {
        NSURL* url = (NSURL*)urlPtr;

        if (truncate || ![[NSFileManager defaultManager] fileExistsAtPath:url.path]) {
            [[NSFileManager defaultManager] createFileAtPath:url.path contents:nil attributes:nil];
        }

        // handle will be nil if the file could not be created or opened
        NSFileHandle* handle = [NSFileHandle fileHandleForWritingToURL:url error:nil];
        if (handle == nil) {
            return NULL;
        }

        if (!truncate) {
            @try {
                [handle seekToEndOfFile];
            } @catch (NSException *e) {
                [handle closeFile];
                return NULL;
            }
        }

        return (void *)[handle retain];
    }
}

void iosCloseFileWriter(void* handlePtr) {
    if (handlePtr == NULL) {
        return;
    }
    @autoreleasepool {
        NSFileHandle* handle = (NSFileHandle*)handlePtr;
        @try {
            [handle synchronizeFile];
            [handle closeFile];
        } @catch (NSException *e) {
            // Ignore close errors so cleanup still releases the handle.
        }
        [handle release];
    }
}

int iosWriteToFile(void* handlePtr, const void* bytes, int len) {
    if (handlePtr == NULL || bytes == NULL || len < 0) {
        return -1;
    }
    @autoreleasepool {
        NSFileHandle* handle = (NSFileHandle*)handlePtr;
        NSData *data = [NSData dataWithBytesNoCopy:(void *)bytes length:(NSUInteger)len freeWhenDone:NO];
        NSError *err = nil;
        if (![handle writeData:data error:&err]) {
            return -1;
        }
        return (int)data.length;
    }
}

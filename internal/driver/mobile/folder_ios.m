//go:build ios

#import <Foundation/Foundation.h>

#import <stdbool.h>
#include <string.h>

static NSArray *listForURL(const char* urlCstr) {
    if (urlCstr == NULL) {
        return nil;
    }
    NSString *urlStr = [NSString stringWithUTF8String:urlCstr];
    NSURL *url = urlStr != nil ? [NSURL URLWithString:urlStr] : nil;
    if (url == nil) {
        return nil;
    }

    return [[NSFileManager defaultManager] contentsOfDirectoryAtURL:url includingPropertiesForKeys:nil options:0 error:nil];
}

bool iosCanList(const char* url) {
    @autoreleasepool {
        return listForURL(url) != nil;
    }
}

bool iosCreateListable(const char* urlCstr) {
    if (urlCstr == NULL) {
        return false;
    }
    @autoreleasepool {
        NSString *urlStr = [NSString stringWithUTF8String:urlCstr];
        NSURL *url = urlStr != nil ? [NSURL URLWithString:urlStr] : nil;
        if (url == nil) {
            return false;
        }

        return [[NSFileManager defaultManager] createDirectoryAtURL:url withIntermediateDirectories:YES attributes:nil error:nil];
    }
}

char* iosList(const char* url) {
    @autoreleasepool {
        NSArray *children = listForURL(url);
        if (children == nil) {
            return NULL;
        }
        NSString *joined = [children componentsJoinedByString:@"|"];
        const char *utf8 = joined != nil ? [joined UTF8String] : NULL;
        return utf8 != NULL ? strdup(utf8) : NULL;
    }
}

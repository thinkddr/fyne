//go:build !ci && ios

#import <UIKit/UIKit.h>
#include <string.h>

char *documentsPath() {
    @autoreleasepool {
        NSArray *paths = NSSearchPathForDirectoriesInDomains(NSDocumentDirectory, NSUserDomainMask, YES);
        NSString *path = paths.firstObject;
        if (path == nil) {
            return NULL;
        }
        return strdup([path UTF8String]);
    }
}
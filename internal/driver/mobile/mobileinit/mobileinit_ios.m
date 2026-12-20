//go:build darwin && (arm || arm64)

#import <Foundation/Foundation.h>

void log_wrap(const char *logStr) {
    @autoreleasepool {
        NSLog(@"Fyne: %s", logStr);
    }
}

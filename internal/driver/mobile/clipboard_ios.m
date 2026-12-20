//go:build ios

#import <UIKit/UIKit.h>
#import <MobileCoreServices/MobileCoreServices.h>
#include <string.h>

void setClipboardContent(char *content) {
    @autoreleasepool {
        NSString *value = content != NULL ? [NSString stringWithUTF8String:content] : @"";
        [[UIPasteboard generalPasteboard] setString:value ?: @""];
    }
}

char *getClipboardContent() {
    @autoreleasepool {
        NSString *str = [[UIPasteboard generalPasteboard] string];
        if (str == nil) {
            return NULL;
        }
        return strdup([str UTF8String]);
    }
}

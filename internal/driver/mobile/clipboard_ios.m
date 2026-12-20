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
        // UTF8String is NULL for text that is not valid UTF-16 (a lone surrogate, as
        // left by an emoji cut in half), and strdup(NULL) would crash the app.
        const char *utf8 = str != nil ? [str UTF8String] : NULL;
        if (utf8 == NULL) {
            return NULL;
        }
        return strdup(utf8);
    }
}

//go:build !ci && ios && !mobile

#import <UIKit/UIKit.h>

void openURL(char *urlStr) {
    if (urlStr == NULL) {
        return;
    }
    @autoreleasepool {
        NSString *raw = [NSString stringWithUTF8String:urlStr];
        NSURL *url = raw != nil ? [[NSURL URLWithString:raw] retain] : nil;
        if (url == nil) {
            return;
        }
        dispatch_async(dispatch_get_main_queue(), ^{
            [[UIApplication sharedApplication] openURL:url options:@{} completionHandler:nil];
            [url release];
        });
    }
}


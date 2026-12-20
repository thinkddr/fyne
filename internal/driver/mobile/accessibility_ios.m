//go:build ios

#import <UIKit/UIKit.h>

static NSMutableArray<NSDictionary *> *pendingNodes = nil;

static UIView* getContainerView(void) {
    UIWindow *window = nil;
    for (UIScene *scene in [UIApplication sharedApplication].connectedScenes) {
        if (![scene isKindOfClass:[UIWindowScene class]]) {
            continue;
        }
        for (UIWindow *w in ((UIWindowScene *)scene).windows) {
            if (w.isKeyWindow) {
                window = w;
                break;
            }
            if (window == nil) {
                window = w;
            }
        }
        if (window != nil && window.isKeyWindow) {
            break;
        }
    }
    if (window == nil) {
        return nil;
    }

    UIViewController *rootVC = window.rootViewController;
    if (rootVC == nil) {
        return nil;
    }

    return rootVC.view;
}

void clearAccessibilityNodesIOS(void) {
    @autoreleasepool {
        [pendingNodes release];
        pendingNodes = [[NSMutableArray alloc] init];
    }
}

void addAccessibilityNodeIOS(int role, const char *label,
    float x, float y, float width, float height) {
    @autoreleasepool {
        if (pendingNodes == nil) {
            return;
        }
        NSString *text = label ? [NSString stringWithUTF8String:label] : @"";
        [pendingNodes addObject:@{
            @"role": @(role),
            @"label": text ?: @"",
            @"x": @(x),
            @"y": @(y),
            @"w": @(width),
            @"h": @(height),
        }];
    }
}

void commitAccessibilityNodesIOS(void) {
    @autoreleasepool {
        NSArray<NSDictionary *> *snapshot = [pendingNodes copy];
        [pendingNodes release];
        pendingNodes = nil;

        dispatch_async(dispatch_get_main_queue(), ^{
            UIView *container = getContainerView();
            if (container == nil) {
                [snapshot release];
                return;
            }

            CGFloat scale = container.contentScaleFactor;
            if (scale <= 0) {
                scale = 1.0;
            }
            NSMutableArray<UIAccessibilityElement *> *elements =
                [NSMutableArray arrayWithCapacity:snapshot.count];
            for (NSDictionary *n in snapshot) {
                UIAccessibilityElement *elem = [[[UIAccessibilityElement alloc]
                    initWithAccessibilityContainer:container] autorelease];
                elem.accessibilityLabel = n[@"label"];
                switch ([n[@"role"] intValue]) {
                    case 1:
                        elem.accessibilityTraits = UIAccessibilityTraitButton;
                        break;
                    case 2:
                        elem.accessibilityTraits = UIAccessibilityTraitStaticText;
                        break;
                    case 3:
                        elem.accessibilityTraits = UIAccessibilityTraitLink;
                        break;
                    default:
                        elem.accessibilityTraits = UIAccessibilityTraitNone;
                        break;
                }
                CGRect frame = CGRectMake(
                    [n[@"x"] floatValue] / scale,
                    [n[@"y"] floatValue] / scale,
                    [n[@"w"] floatValue] / scale,
                    [n[@"h"] floatValue] / scale);
                elem.accessibilityFrame = UIAccessibilityConvertFrameToScreenCoordinates(frame, container);
                [elements addObject:elem];
            }
            container.accessibilityElements = elements;
            UIAccessibilityPostNotification(UIAccessibilityLayoutChangedNotification, nil);
            [snapshot release];
        });
    }
}

void setupAccessibilityIOS(void) {
    // No-op: the container view is looked up dynamically on the main thread.
}

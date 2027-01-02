// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && ios

#include "_cgo_export.h"
#include <pthread.h>
#include <stdio.h>
#include <sys/utsname.h>
#include "ios_view_geometry.h"

#import <UIKit/UIKit.h>
#import <MobileCoreServices/MobileCoreServices.h>
#import <GLKit/GLKit.h>
#import <OpenGLES/ES2/gl.h>
#import <UserNotifications/UserNotifications.h>
#import <BackgroundTasks/BackgroundTasks.h>
#import <objc/runtime.h>

struct utsname sysInfo;

@interface GoAppAppController : GLKViewController<UIContentContainer, GLKViewDelegate, UIPencilInteractionDelegate>
- (void)updateGeometry;
- (void)pauseRendering;
- (void)resumeRendering;
- (void)teardown;
@end

@interface GoInputView : UITextField<UITextFieldDelegate>
@end

@interface GoAppAppDelegate : UIResponder<UIApplicationDelegate>
@property (strong, nonatomic) UIWindow *window;
@property (strong, nonatomic) GoAppAppController *controller;
@end

@interface GoAppSceneDelegate : UIResponder<UIWindowSceneDelegate>
@property (strong, nonatomic) UIWindow *window;
// The options of a scene that connected without being in the foreground: what waited
// for a user interface, and the scene's URLs after it, wait for its first foreground.
@property (strong, nonatomic) UISceneConnectionOptions *pendingConnection;
@end

// The app refresh task is the first entry of BGTaskSchedulerPermittedIdentifiers; an
// app that declares none never gets one. See mobile.BackgroundDriver.
static NSString *backgroundRefreshIdentifier(void) {
	NSArray *identifiers = [[NSBundle mainBundle] objectForInfoDictionaryKey:@"BGTaskSchedulerPermittedIdentifiers"];
	if (![identifiers isKindOfClass:[NSArray class]] || identifiers.count == 0 || ![identifiers[0] isKindOfClass:[NSString class]]) {
		return nil;
	}
	return identifiers[0];
}

// Must run before launching finishes: BGTaskScheduler throws afterwards.
static void registerBackgroundRefresh(void) {
	NSString *identifier = backgroundRefreshIdentifier();
	if (identifier == nil) {
		return;
	}
	[[BGTaskScheduler sharedScheduler] registerForTaskWithIdentifier:identifier usingQueue:nil launchHandler:^(BGTask *task) {
		// Retained until completeBackgroundRefresh, which Go calls exactly once.
		uintptr_t handle = (uintptr_t)CFBridgingRetain(task);
		// Known to Go before it can expire: a task that expires before its handler starts
		// (the main thread busy) is completed at once and the handler never runs.
		backgroundRefreshReceived(handle);
		task.expirationHandler = ^{
			backgroundRefreshExpired(handle);
		};
		// The launch handler runs on a background queue, and the delegate's protected
		// data notifications can reach a suspended app late: ask UIKit now, on the main
		// thread, before the handler reads anything.
		dispatch_async(dispatch_get_main_queue(), ^{
			protectedDataChanged([UIApplication sharedApplication].isProtectedDataAvailable);
			backgroundRefreshStarted(handle);
		});
	}];
}

// A new request replaces the pending one. Zero or less requests nothing.
static void scheduleBackgroundRefresh(double seconds) {
	NSString *identifier = backgroundRefreshIdentifier();
	if (seconds <= 0 || identifier == nil) {
		return;
	}
	// No ARC in this file (cgo): the request is autoreleased, not leaked on each transition.
	BGAppRefreshTaskRequest *request = [[[BGAppRefreshTaskRequest alloc] initWithIdentifier:identifier] autorelease];
	request.earliestBeginDate = [NSDate dateWithTimeIntervalSinceNow:seconds];
	NSError *error = nil;
	if (![[BGTaskScheduler sharedScheduler] submitTaskRequest:request error:&error]) {
		NSLog(@"fyne: the app refresh task was not scheduled: %@", error);
	}
}

// Background remote notifications (mobile.RemoteNotificationDriver): the app declares
// the mode in UIBackgroundModes, and the bundle is readable before UIKit launches.
bool remoteNotificationsDeclared(void) {
	@autoreleasepool {
		NSArray *modes = [[NSBundle mainBundle] objectForInfoDictionaryKey:@"UIBackgroundModes"];
		return [modes isKindOfClass:[NSArray class]] && [modes containsObject:@"remote-notification"];
	}
}

// No permission prompt: a background notification shows nothing. The token arrives in
// the delegate, as remoteTokenReceived.
void registerForRemoteNotifications(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[[UIApplication sharedApplication] registerForRemoteNotifications];
	});
}

// Called exactly once per notification by Go (remote.go), with RemoteNewData, RemoteNoData
// or RemoteFailed; it releases the copy of the completion handler made when it arrived
// (no ARC in this file: cgo compiles it without).
void completeRemoteNotification(uintptr_t handle, int result) {
	dispatch_async(dispatch_get_main_queue(), ^{
		void (^completion)(UIBackgroundFetchResult) = (void (^)(UIBackgroundFetchResult))(void *)handle;
		UIBackgroundFetchResult r = UIBackgroundFetchResultFailed;
		if (result == 0) {
			r = UIBackgroundFetchResultNewData;
		} else if (result == 1) {
			r = UIBackgroundFetchResultNoData;
		}
		completion(r);
		[completion release];
	});
}

void completeBackgroundRefresh(uintptr_t handle, bool ok, double next) {
	dispatch_async(dispatch_get_main_queue(), ^{
		BGTask *task = (BGTask *)CFBridgingRelease((CFTypeRef)handle);
		scheduleBackgroundRefresh(next);
		[task setTaskCompletedWithSuccess:ok ? YES : NO];
	});
}

@implementation GoAppAppDelegate
- (void)dealloc {
	[_controller teardown];
	[_controller release];
	[_window release];
	[super dealloc];
}

- (BOOL)application:(UIApplication *)application didFinishLaunchingWithOptions:(NSDictionary *)launchOptions {
    int scale = 1;
    if ([[UIScreen mainScreen] respondsToSelector:@selector(displayLinkWithTarget:selector:)]) {
		scale = (int)[UIScreen mainScreen].scale; // either 1.0, 2.0, or 3.0.
	}
    CGSize size = [UIScreen mainScreen].nativeBounds.size;
    setDisplayMetrics((int)size.width, (int)size.height, scale);

	lifecycleAlive();
	// The window is created by GoAppSceneDelegate: from the iOS 27 SDK on, UIKit refuses
	// to launch an app that does not adopt the scene lifecycle (it traps in
	// _UIApplicationEvaluateRuntimeIssueForNoSceneLifecycleAdoption).

	UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
	center.delegate = (id) self;

	NSURL *incoming = launchOptions[UIApplicationLaunchOptionsURLKey];
	if (incoming != nil) {
		urlOpened((char *)[[incoming absoluteString] UTF8String]);
	}

	registerBackgroundRefresh();
	// Without a scene yet: UIKit launched the app for background work if the state is
	// background now. Protected data is unavailable when it launched with the device locked.
	if (application.applicationState == UIApplicationStateBackground) {
		enterBackground();
	}
	launchFinished(application.applicationState == UIApplicationStateBackground, application.isProtectedDataAvailable);
	return YES;
}

- (void)application:(UIApplication *)application didRegisterForRemoteNotificationsWithDeviceToken:(NSData *)deviceToken {
	const unsigned char *bytes = deviceToken.bytes;
	NSMutableString *hex = [NSMutableString stringWithCapacity:deviceToken.length * 2];
	for (NSUInteger i = 0; i < deviceToken.length; i++) {
		[hex appendFormat:@"%02x", bytes[i]];
	}
	remoteTokenReceived((char *)[hex UTF8String], NULL);
}

- (void)application:(UIApplication *)application didFailToRegisterForRemoteNotificationsWithError:(NSError *)error {
	remoteTokenReceived(NULL, (char *)[[error localizedDescription] UTF8String]);
}

// A background notification: the payload is never read (the app fetches what changed from
// its own servers). Protected data is asked for here, on the main thread, as the delegate's
// notifications can reach a suspended app late.
// It is application:didReceiveRemoteNotification:fetchCompletionHandler: only in an app
// that declares the background mode (runApp adds it then): elsewhere UIKit would see the
// method, warn that the mode is missing and wake the app for nothing.
- (void)goApplication:(UIApplication *)application didReceiveRemoteNotification:(NSDictionary *)userInfo fetchCompletionHandler:(void (^)(UIBackgroundFetchResult))completionHandler {
	protectedDataChanged(application.isProtectedDataAvailable);
	// The copy is the one reference completeRemoteNotification releases.
	remoteNotificationReceived((uintptr_t)(void *)[completionHandler copy]);
}

- (void)applicationProtectedDataWillBecomeUnavailable:(UIApplication *)application {
	protectedDataChanged(false);
}

- (void)applicationProtectedDataDidBecomeAvailable:(UIApplication *)application {
	protectedDataChanged(true);
}

- (UISceneConfiguration *)application:(UIApplication *)application configurationForConnectingSceneSession:(UISceneSession *)session options:(UISceneConnectionOptions *)options {
	UISceneConfiguration *config = [[[UISceneConfiguration alloc] initWithName:@"Default" sessionRole:session.role] autorelease];
	config.delegateClass = [GoAppSceneDelegate class];
	return config;
}

- (BOOL)application:(UIApplication *)application openURL:(NSURL *)url options:(NSDictionary<UIApplicationOpenURLOptionsKey,id> *)options {
	if (url != nil) {
		urlOpened((char *)[[url absoluteString] UTF8String]);
	}
	return YES;
}

// Universal Links: an https link the app is associated with (apple-app-site-association
// plus the associated-domains entitlement) arrives as a browsing-web user activity, not
// through openURL. iOS calls this both on a cold start (after didFinishLaunching) and
// while running, so the URL goes to the same handler as a custom scheme.
- (BOOL)application:(UIApplication *)application continueUserActivity:(NSUserActivity *)userActivity restorationHandler:(void (^)(NSArray<id<UIUserActivityRestoring>> *))restorationHandler {
	if ([userActivity.activityType isEqualToString:NSUserActivityTypeBrowsingWeb] && userActivity.webpageURL != nil) {
		urlOpened((char *)[[userActivity.webpageURL absoluteString] UTF8String]);
		return YES;
	}
	return NO;
}

- (void)applicationWillEnterForeground:(UIApplication *)application {
	[self.controller resumeRendering];
}

- (void)applicationDidBecomeActive:(UIApplication * )application {
	[self.controller resumeRendering];
	lifecycleFocused();
}

- (void)applicationWillResignActive:(UIApplication *)application {
	cancelAllTouches();
	lifecycleVisible();
}

- (void)applicationDidEnterBackground:(UIApplication *)application {
	cancelAllTouches();
	[self.controller pauseRendering];
	lifecycleAlive();
	scheduleBackgroundRefresh(backgroundRefreshInterval());
}

- (void)applicationWillTerminate:(UIApplication *)application {
	lifecycleDead();
}

- (void)applicationDidReceiveMemoryWarning:(UIApplication *)application {
	lifecycleMemoryWarning();
}

- (void)documentPicker:(UIDocumentPickerViewController *)controller didPickDocumentsAtURLs:(NSArray <NSURL *>*)urls {
    if ([urls count] == 0) {
        return;
    }

    NSURL* url = urls[0];
    NSURL* toClose = NULL;
    BOOL secured = [url startAccessingSecurityScopedResource];
    if (secured) {
        // Retain for Go: closeFileResource releases it when the reader/writer closes.
        toClose = [url retain];
    }

    filePickerReturned((char*)[[url description] UTF8String], toClose);
}

- (void)documentPickerWasCancelled:(UIDocumentPickerViewController *)controller {
    filePickerReturned("", NULL);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
	completionHandler(UNNotificationPresentationOptionAlert);
}
@end

// GoAppSceneDelegate owns the window and receives what the scene lifecycle moves away
// from the application delegate: incoming URLs, Universal Links and the foreground and
// background transitions.
@implementation GoAppSceneDelegate
- (void)dealloc {
	[_pendingConnection release];
	[_window release];
	[super dealloc];
}

- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)connectionOptions {
	if (![scene isKindOfClass:[UIWindowScene class]]) {
		return;
	}
	GoAppAppDelegate *app = (GoAppAppDelegate *)[UIApplication sharedApplication].delegate;
	if (app.controller != nil) {
		[app.controller teardown];
		app.controller = nil;
	}
	self.window = [[[UIWindow alloc] initWithWindowScene:(UIWindowScene *)scene] autorelease];
	app.controller = [[[GoAppAppController alloc] initWithNibName:nil bundle:nil] autorelease];
	self.window.rootViewController = app.controller;
	app.window = self.window;

	// UIKit can connect a scene that is not in the foreground (a system request during
	// background work): nobody is looking, so GPU rendering stays paused and what waits
	// for a user interface, and the scene's URLs after it, wait for its first foreground.
	// A regular launch connects the scene still unattached and brings it to the
	// foreground right after, so it also goes through here.
	UISceneActivationState state = scene.activationState;
	if (state != UISceneActivationStateForegroundActive && state != UISceneActivationStateForegroundInactive) {
		[app.controller pauseRendering];
		self.pendingConnection = connectionOptions;
		return;
	}
	[app.controller resumeRendering];
	[self.window makeKeyAndVisible];
	// update insets once key window is set
	[app.controller updateGeometry];
	[self goScene:scene connectWithOptions:connectionOptions];
}

- (void)sceneDidDisconnect:(UIScene *)scene {
	cancelAllTouches();
	GoAppAppDelegate *app = (GoAppAppDelegate *)[UIApplication sharedApplication].delegate;
	if (app.window == self.window) {
		[app.controller teardown];
		app.controller = nil;
		app.window = nil;
	}
	self.window.rootViewController = nil;
	self.window = nil;
	self.pendingConnection = nil;
	lifecycleAlive();
}

- (void)goScene:(UIScene *)scene connectWithOptions:(UISceneConnectionOptions *)connectionOptions {
	// What the app deferred until it had a user interface, before this scene's URLs.
	sceneWillConnect();
	[self scene:scene openURLContexts:connectionOptions.URLContexts];
	for (NSUserActivity *activity in connectionOptions.userActivities) {
		[self scene:scene continueUserActivity:activity];
	}
}

// Connects a scene that connected outside the foreground. sceneWillEnterForeground is
// where it happens; sceneDidBecomeActive only makes sure it does before the scene is used.
- (void)connectPendingScene:(UIScene *)scene {
	UISceneConnectionOptions *pending = self.pendingConnection;
	if (pending == nil) {
		return;
	}
	// cgo compiles this file without ARC, and the property holds the only reference
	// to the options: they are let go after the connection, never before it.
	[self goScene:scene connectWithOptions:pending];
	self.pendingConnection = nil;
}

- (void)sceneWillEnterForeground:(UIScene *)scene {
	GoAppAppDelegate *app = (GoAppAppDelegate *)[UIApplication sharedApplication].delegate;
	[app.controller resumeRendering];
	if (self.window != nil && !self.window.isKeyWindow) {
		[self.window makeKeyAndVisible];
		[app.controller updateGeometry];
	}
	[self connectPendingScene:scene];
}

- (void)scene:(UIScene *)scene openURLContexts:(NSSet<UIOpenURLContext *> *)contexts {
	for (UIOpenURLContext *c in contexts) {
		if (c.URL != nil) {
			urlOpened((char *)[[c.URL absoluteString] UTF8String]);
		}
	}
}

- (void)scene:(UIScene *)scene continueUserActivity:(NSUserActivity *)userActivity {
	if ([userActivity.activityType isEqualToString:NSUserActivityTypeBrowsingWeb] && userActivity.webpageURL != nil) {
		urlOpened((char *)[[userActivity.webpageURL absoluteString] UTF8String]);
	}
}

- (void)sceneDidBecomeActive:(UIScene *)scene {
	GoAppAppDelegate *app = (GoAppAppDelegate *)[UIApplication sharedApplication].delegate;
	[app.controller resumeRendering];
	if (self.window != nil && !self.window.isKeyWindow) {
		[self.window makeKeyAndVisible];
		[app.controller updateGeometry];
	}
	[self connectPendingScene:scene];
	lifecycleFocused();
}

- (void)sceneWillResignActive:(UIScene *)scene {
	cancelAllTouches();
	lifecycleVisible();
}

- (void)sceneDidEnterBackground:(UIScene *)scene {
	cancelAllTouches();
	GoAppAppDelegate *app = (GoAppAppDelegate *)[UIApplication sharedApplication].delegate;
	[app.controller pauseRendering];
	lifecycleAlive();
	scheduleBackgroundRefresh(backgroundRefreshInterval());
}
@end

@interface GoAppAppController ()
@property (strong, nonatomic) EAGLContext *context;
@property (strong, nonatomic) GLKView *glview;
@property (strong, nonatomic) CADisplayLink *displayLink;
@property (strong, nonatomic) GoInputView *inputView;
@property (nonatomic) CGRect keyboardFrame;
@end

@implementation GoAppAppController
- (void)viewWillAppear:(BOOL)animated
{
	// TODO: replace by swapping out GLKViewController for a UIVIewController.
	[super viewWillAppear:animated];
	self.paused = YES;

    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(keyboardWillChangeFrame:) name:UIKeyboardWillChangeFrameNotification object:nil];
    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(keyboardWillHide:) name:UIKeyboardWillHideNotification object:nil];
}

- (void)viewWillDisappear:(BOOL)animated {
    [super viewWillDisappear:animated];

    [[NSNotificationCenter defaultCenter] removeObserver:self name:UIKeyboardWillChangeFrameNotification object:nil];
    [[NSNotificationCenter defaultCenter] removeObserver:self name:UIKeyboardWillHideNotification object:nil];
}

- (void)viewDidLoad {
	[super viewDidLoad];
	self.context = [[[EAGLContext alloc] initWithAPI:kEAGLRenderingAPIOpenGLES2] autorelease];
	self.inputView = [[[GoInputView alloc] initWithFrame:CGRectMake(0, 0, 0, 0)] autorelease];
	self.inputView.delegate = self.inputView;
	self.inputView.autocapitalizationType = UITextAutocapitalizationTypeNone;
	self.inputView.autocorrectionType = UITextAutocorrectionTypeNo;
	[self.view addSubview:self.inputView];
	self.glview = (GLKView*)self.view;
	// Fyne disables GL_DEPTH_TEST on mobile; skip allocating an unused 24-bit depth buffer.
	self.glview.drawableDepthFormat = GLKViewDrawableDepthFormatNone;
	self.glview.multipleTouchEnabled = true; // TODO expose setting to user.
	self.glview.context = self.context;
	self.glview.userInteractionEnabled = YES;
	self.keyboardFrame = CGRectNull;

	// Permanently disable GLKViewController's own 30 FPS draw loop; without
	// resumeOnDidBecomeActive = NO it resumes automatically on every activation
	// and calls [GLKView display] unconditionally, risking background GPU kills
	// (gpus_ReturnNotPermittedKillClient) and continuous idle framebuffer presents.
	self.paused = YES;
	self.resumeOnDidBecomeActive = NO;
	self.pauseOnWillResignActive = YES;
	self.preferredFramesPerSecond = 0;

    self.glview.enableSetNeedsDisplay = NO;
    self.displayLink = [CADisplayLink displayLinkWithTarget:self selector:@selector(render:)];
    [self setTouching:NO];
    self.displayLink.paused = (isBackgrounded() || [UIApplication sharedApplication].applicationState == UIApplicationStateBackground);
    [self.displayLink addToRunLoop:[NSRunLoop currentRunLoop] forMode:NSRunLoopCommonModes];

	// Double tapping an Apple Pencil.
	UIPencilInteraction *pencil = [[[UIPencilInteraction alloc] init] autorelease];
	pencil.delegate = self;
	[self.view addInteraction:pencil];

	// The wheel of a mouse and the two finger scroll of a trackpad: UIKit gives them to
	// gesture recognizers only. This one takes no touches.
	if (@available(iOS 13.4, *)) {
		UIPanGestureRecognizer *wheel = [[[UIPanGestureRecognizer alloc] initWithTarget:self action:@selector(wheelScrolled:)] autorelease];
		wheel.allowedScrollTypesMask = UIScrollTypeMaskAll;
		wheel.allowedTouchTypes = @[];
		[self.view addGestureRecognizer:wheel];
	}
}

// While something touches the screen, frames come as fast as it can show them: up to 120 Hz
// on the iPad Pro and, with CADisableMinimumFrameDurationOnPhone in Info.plist, on the
// iPhones with ProMotion. The rest of the time 60 are enough, and take less battery.
- (void)setTouching:(BOOL)touching {
	if (@available(iOS 15.0, *)) {
		float fastest = touching ? 120 : 60;
		self.displayLink.preferredFrameRateRange = CAFrameRateRangeMake(60, fastest, fastest);
	}
}

- (void)pauseRendering {
	BOOL wasBackgrounded = isBackgrounded();
	self.paused = YES;
	self.displayLink.paused = YES;
	enterBackground();
	if (!wasBackgrounded && self.context != nil) {
		// Apple TN2277: finish all submitted OpenGL ES commands and detach the context
		// once on the foreground-to-background transition so iOS does not kill the
		// app with gpus_ReturnNotPermittedKillClient on suspend. Never call glFinish
		// again if already backgrounded (e.g. duplicate callbacks or scene disconnect).
		if ([EAGLContext setCurrentContext:self.context]) {
			glFinish();
			[EAGLContext setCurrentContext:nil];
		}
	}
}

- (void)resumeRendering {
	self.paused = YES;
	leaveBackground();
	self.displayLink.paused = NO;
}

- (void)teardown {
	[self pauseRendering];
	[[NSNotificationCenter defaultCenter] removeObserver:self];
	[self.displayLink invalidate];
	self.displayLink = nil;
	if (self.glview != nil) {
		self.glview.context = nil;
	}
	if (self.context != nil) {
		self.context = nil;
		resetGLContext();
	}
}

- (void)dealloc {
	[[NSNotificationCenter defaultCenter] removeObserver:self];
	[self.displayLink invalidate];
	[_displayLink release];
	[_inputView release];
	[_glview release];
	[_context release];
	[super dealloc];
}

- (void)updateGeometry {
	UIWindow *window = self.view.window;
	UIWindowScene *scene = window.windowScene;
	if (scene == nil) {
		return; // viewDidLoad can run before the view has joined its scene.
	}
	CGRect bounds = self.view.bounds;
	CGFloat scale = self.view.contentScaleFactor;
	int width = ios_drawable_pixels(bounds.size.width, scale);
	int height = ios_drawable_pixels(bounds.size.height, scale);
	if (width == 0 || height == 0) {
		return;
	}
	UIInterfaceOrientation orientation;
	if (@available(iOS 16.0, *)) {
		orientation = scene.effectiveGeometry.interfaceOrientation;
	} else {
		orientation = scene.interfaceOrientation;
	}
	UIEdgeInsets inset = self.view.safeAreaInsets;
#if __IPHONE_OS_VERSION_MAX_ALLOWED >= 260000
	if (@available(iOS 26.0, *)) {
		// Controls can sit on any edge. UIKit adapts one axis per query.
		// These are absolute insets in the attached view, including its safe area.
		UIEdgeInsets horizontal = [self.view edgeInsetsForLayoutRegion:
			[UIViewLayoutRegion safeAreaLayoutRegionWithCornerAdaptation:UIViewLayoutRegionAdaptivityAxisHorizontal]];
		UIEdgeInsets vertical = [self.view edgeInsetsForLayoutRegion:
			[UIViewLayoutRegion safeAreaLayoutRegionWithCornerAdaptation:UIViewLayoutRegionAdaptivityAxisVertical]];
		inset.left = MAX(inset.left, horizontal.left);
		inset.right = MAX(inset.right, horizontal.right);
		inset.top = MAX(inset.top, vertical.top);
		inset.bottom = MAX(inset.bottom, vertical.bottom);
	}
#endif
	CGFloat home = inset.bottom;
	if (!CGRectIsNull(self.keyboardFrame)) {
		CGRect keyboard = [self.view convertRect:self.keyboardFrame fromCoordinateSpace:window.screen.coordinateSpace];
		CGFloat bottom = ios_keyboard_bottom_inset(bounds.size.width, bounds.size.height,
			CGRectGetMinX(keyboard) - CGRectGetMinX(bounds), CGRectGetMinY(keyboard) - CGRectGetMinY(bounds),
			keyboard.size.width, keyboard.size.height);
		inset.bottom = MAX(inset.bottom, bottom);
	}
	setScreen((float)scale);
	updateConfig(width, height, orientation,
		ios_view_pixels(inset.top, scale), ios_view_pixels(inset.bottom, scale),
		ios_view_pixels(inset.left, scale), ios_view_pixels(inset.right, scale),
		ios_view_pixels(home, scale));
}

- (void)viewDidLayoutSubviews {
	[super viewDidLayoutSubviews];
	[self updateGeometry];
}

- (void)viewSafeAreaInsetsDidChange {
	[super viewSafeAreaInsetsDidChange];
	[self updateGeometry];
}

- (void)viewWillTransitionToSize:(CGSize)ptSize withTransitionCoordinator:(id<UIViewControllerTransitionCoordinator>)coordinator {
	[super viewWillTransitionToSize:ptSize withTransitionCoordinator:coordinator];
	[coordinator animateAlongsideTransition:^(id<UIViewControllerTransitionCoordinatorContext> context) {
		// TODO(crawshaw): come up with a plan to handle animations.
	} completion:^(id<UIViewControllerTransitionCoordinatorContext> context) {
		[self updateGeometry];
	}];
}

- (void)render:(CADisplayLink*)displayLink {
    if (self.displayLink.paused || isBackgrounded() || [UIApplication sharedApplication].applicationState == UIApplicationStateBackground) {
        return;
    }
    int drawState = needsDraw();
    if (drawState == 1) {
        [self.glview display];
    } else if (drawState == 2 && self.context != nil) {
        // Drain off-frame GL maintenance (such as DeleteTexture) without calling
        // [GLKView display], which would present an unrendered backbuffer.
        if ([EAGLContext setCurrentContext:self.context]) {
            drainGLWork();
        }
    }
}

- (void)glkView:(GLKView *)view drawInRect:(CGRect)rect {
    if (isBackgrounded() || [UIApplication sharedApplication].applicationState == UIApplicationStateBackground) {
        return;
    }
    drawloop();
}

#define TOUCH_TYPE_BEGIN 0 // touch.TypeBegin
#define TOUCH_TYPE_MOVE  1 // touch.TypeMove
#define TOUCH_TYPE_END   2 // touch.TypeEnd
#define TOUCH_TYPE_CANCEL 3 // touch.TypeCancel

#define TOUCH_TOOL_FINGER 0 // touch.ToolFinger
#define TOUCH_TOOL_PEN    1 // touch.ToolPen
#define TOUCH_TOOL_MOUSE  3 // touch.ToolMouse

static void sendTouches(int change, NSSet* touches, UIView *view) {
	CGFloat scale = view.contentScaleFactor;
	for (UITouch* touch in touches) {
		if (touch.type == UITouchTypePencil) {
			continue; // sendPencil
		}
		int tool = TOUCH_TOOL_FINGER;
		if (@available(iOS 13.4, *)) {
			if (touch.type == UITouchTypeIndirectPointer) {
				tool = TOUCH_TOOL_MOUSE;
			}
		}
		CGPoint p = [touch locationInView:view];
		sendTouch((GoUintptr)touch, (GoUintptr)change, (GoUintptr)tool, p.x*scale, p.y*scale, 0);
	}
}

// The force of an Apple Pencil, from 0 to 1 as Safari gives it. An average touch is 1 in
// UIKit, about a quarter of the maximum.
static float pencilPressure(UITouch *touch) {
	return touch.maximumPossibleForce > 0 ? touch.force / touch.maximumPossibleForce : 0;
}

// An Apple Pencil is measured up to 240 times per second, four for each touch event at
// 60 Hz: the ones in between are the coalesced touches. The last of them is the touch.
static void sendPencil(int change, NSSet* touches, UIEvent *event, UIView *view) {
	CGFloat scale = view.contentScaleFactor;
	for (UITouch* touch in touches) {
		if (touch.type != UITouchTypePencil) {
			continue;
		}
		if (change == TOUCH_TYPE_MOVE || change == TOUCH_TYPE_END) {
			NSArray<UITouch *> *measured = [event coalescedTouchesForTouch:touch];
			for (NSUInteger i = 0; i + 1 < measured.count; i++) {
				CGPoint p = [measured[i] preciseLocationInView:view];
				addTouchSample(p.x*scale, p.y*scale, pencilPressure(measured[i]));
			}
		}
		CGPoint p = [touch preciseLocationInView:view];
		sendTouch((GoUintptr)touch, (GoUintptr)change, (GoUintptr)TOUCH_TOOL_PEN, p.x*scale, p.y*scale, pencilPressure(touch));
	}
}

// stillTouching tells whether something is on the screen after the event.
static BOOL stillTouching(UIEvent *event) {
	for (UITouch *touch in event.allTouches) {
		if (touch.phase != UITouchPhaseEnded && touch.phase != UITouchPhaseCancelled) {
			return YES;
		}
	}
	return NO;
}

- (void)touchesBegan:(NSSet*)touches withEvent:(UIEvent*)event {
	[self setTouching:YES];
	sendPencil(TOUCH_TYPE_BEGIN, touches, event, self.view);
	sendTouches(TOUCH_TYPE_BEGIN, touches, self.view);
}

- (void)touchesMoved:(NSSet*)touches withEvent:(UIEvent*)event {
	sendPencil(TOUCH_TYPE_MOVE, touches, event, self.view);
	sendTouches(TOUCH_TYPE_MOVE, touches, self.view);
}

- (void)touchesEnded:(NSSet*)touches withEvent:(UIEvent*)event {
	[self setTouching:stillTouching(event)];
	sendPencil(TOUCH_TYPE_END, touches, event, self.view);
	sendTouches(TOUCH_TYPE_END, touches, self.view);
}

- (void)touchesCancelled:(NSSet*)touches withEvent:(UIEvent*)event {
	[self setTouching:stillTouching(event)];
	sendPencil(TOUCH_TYPE_CANCEL, touches, event, self.view);
	sendTouches(TOUCH_TYPE_CANCEL, touches, self.view);
}

- (void)pencilInteractionDidTap:(UIPencilInteraction *)interaction {
	if (UIPencilInteraction.preferredTapAction != UIPencilPreferredActionIgnore) {
		pencilDoubleTapped();
	}
}

- (void)wheelScrolled:(UIPanGestureRecognizer *)wheel {
	if (wheel.state != UIGestureRecognizerStateBegan && wheel.state != UIGestureRecognizerStateChanged) {
		return;
	}
	CGFloat scale = self.view.contentScaleFactor;
	CGPoint at = [wheel locationInView:self.view];
	CGPoint moved = [wheel translationInView:self.view];
	[wheel setTranslation:CGPointZero inView:self.view];
	wheelScrolled(at.x*scale, at.y*scale, moved.x, moved.y);
}

- (void) traitCollectionDidChange: (UITraitCollection *) previousTraitCollection {
    [super traitCollectionDidChange: previousTraitCollection];

	[self updateGeometry];
}

- (void)keyboardWillChangeFrame:(NSNotification *)note {
	NSValue *frame = note.userInfo[UIKeyboardFrameEndUserInfoKey];
	self.keyboardFrame = frame == nil ? CGRectNull : frame.CGRectValue;
	[self updateGeometry];
}

- (void)keyboardWillHide:(NSNotification *)note {
	self.keyboardFrame = CGRectNull;
	[self updateGeometry];
}

@end

@implementation GoInputView

- (BOOL)canBecomeFirstResponder {
    return YES;
}

- (void)deleteBackward {
    keyboardDelete();
}

-(BOOL)textField:(UITextField *)textField shouldChangeCharactersInRange:(NSRange)range replacementString:(NSString *)string {
    keyboardTyped((char *)[string UTF8String]);
    return NO;
}

- (BOOL)textFieldShouldReturn:(UITextField *)textField {
    if ([self returnKeyType] != UIReturnKeyDone) {
        keyboardTyped("\n");
        return YES;
    }

    dispatch_async(dispatch_get_main_queue(), ^{
        [self resignFirstResponder];
    });

    return NO;
}

@end

void runApp(void) {
	char * argv[] = {};
	@autoreleasepool {
		// Before UIKit looks at the delegate: see goApplication:didReceiveRemoteNotification:.
		if (remoteNotificationsDeclared()) {
			Method m = class_getInstanceMethod([GoAppAppDelegate class], @selector(goApplication:didReceiveRemoteNotification:fetchCompletionHandler:));
			class_addMethod([GoAppAppDelegate class], @selector(application:didReceiveRemoteNotification:fetchCompletionHandler:),
				method_getImplementation(m), method_getTypeEncoding(m));
		}
		UIApplicationMain(0, argv, nil, NSStringFromClass([GoAppAppDelegate class]));
	}
}

void makeCurrentContext(GLintptr context) {
	@autoreleasepool {
		EAGLContext* ctx = (EAGLContext*)context;
		if (![EAGLContext setCurrentContext:ctx]) {
			// TODO(crawshaw): determine how terrible this is. Exit?
			NSLog(@"failed to set current context");
		}
	}
}

void swapBuffers(GLintptr context) {
	if (isBackgrounded()) {
		return;
	}
	__block EAGLContext* ctx = (EAGLContext*)context;
	dispatch_sync(dispatch_get_main_queue(), ^{
		if (isBackgrounded() || [UIApplication sharedApplication].applicationState == UIApplicationStateBackground) {
			return;
		}
		[EAGLContext setCurrentContext:ctx];
		[ctx presentRenderbuffer:GL_RENDERBUFFER];
	});
}

uint64_t threadID() {
	uint64_t id;
	if (pthread_threadid_np(pthread_self(), &id)) {
		abort();
	}
	return id;
}

bool isDark() {
    UIWindow *window = [[[UIApplication sharedApplication] delegate] window];
    UIViewController *rootVC = window.rootViewController;
    UITraitCollection *traits = rootVC != nil ? rootVC.traitCollection : [UITraitCollection currentTraitCollection];
    return traits.userInterfaceStyle == UIUserInterfaceStyleDark;
}

#define DEFAULT_KEYBOARD_CODE 0
#define SINGLELINE_KEYBOARD_CODE 1
#define NUMBER_KEYBOARD_CODE 2

void showKeyboard(int keyboardType) {
    @autoreleasepool {
        dispatch_async(dispatch_get_main_queue(), ^{
            GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
            GoInputView *view = appDelegate.controller.inputView;
            if (view == nil) {
                return;
            }
            switch (keyboardType)
            {
                case DEFAULT_KEYBOARD_CODE:
                    [view setKeyboardType:UIKeyboardTypeDefault];
                    [view setReturnKeyType:UIReturnKeyDefault];
                    break;
                case SINGLELINE_KEYBOARD_CODE:
                    [view setKeyboardType:UIKeyboardTypeDefault];
                    [view setReturnKeyType:UIReturnKeyDone];
                    break;
                case NUMBER_KEYBOARD_CODE:
                    [view setKeyboardType:UIKeyboardTypeNumberPad];
                    [view setReturnKeyType:UIReturnKeyDone];
                    break;
                default:
                    NSLog(@"unknown keyboard type, use default");
                    [view setKeyboardType:UIKeyboardTypeDefault];
                    [view setReturnKeyType:UIReturnKeyDefault];
                    break;
            }
            // refresh settings if keyboard is already open
            [view reloadInputViews];

            [view becomeFirstResponder];
        });
    }
}

void hideKeyboard() {
    @autoreleasepool {
        dispatch_async(dispatch_get_main_queue(), ^{
            GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
            GoInputView *view = appDelegate.controller.inputView;
            [view resignFirstResponder];
        });
    }
}

NSMutableArray *docTypesForMimeExts(char *mimes, char *exts) {
    NSMutableArray *docTypes = [NSMutableArray array];
    if (mimes != NULL && strlen(mimes) > 0) {
        NSString *mimeList = [NSString stringWithUTF8String:mimes];

        if ([mimeList isEqualToString:@"application/x-directory"]) {
            [docTypes addObject:(NSString*)kUTTypeFolder];
        } else {
            NSArray *mimeItems = [mimeList componentsSeparatedByString:@"|"];

            for (NSString *mime in mimeItems)  {
                NSString *UTI = [(NSString *)UTTypeCreatePreferredIdentifierForTag(kUTTagClassMIMEType, (CFStringRef)mime, NULL) autorelease];
                if (UTI != nil) {
                    [docTypes addObject:UTI];
                }
            }
        }
    } else if (exts != NULL && strlen(exts) > 0) {
        NSString *extList = [NSString stringWithUTF8String:exts];
        NSArray *extItems = [extList componentsSeparatedByString:@"|"];

        for (NSString *ext in extItems)  {
            NSString *UTI = [(NSString *)UTTypeCreatePreferredIdentifierForTag(kUTTagClassFilenameExtension, (CFStringRef)ext, NULL) autorelease];
            if (UTI != nil) {
                [docTypes addObject:UTI];
            }
        }
    }
    if ([docTypes count] == 0) {
        [docTypes addObject:@"public.data"];
    }

    return docTypes;
}

void showFileOpenPicker(char* mimes, char *exts) {
    @autoreleasepool {
        // Copy C strings before returning to Go (which frees them via defer C.free),
        // and construct/present UIKit objects strictly on the main thread.
        NSMutableArray *docTypes = [docTypesForMimeExts(mimes, exts) retain];

        dispatch_async(dispatch_get_main_queue(), ^{
            GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
            if (appDelegate.controller != nil) {
                UIDocumentPickerViewController *documentPicker = [[[UIDocumentPickerViewController alloc]
                    initWithDocumentTypes:docTypes inMode:UIDocumentPickerModeOpen] autorelease];
                documentPicker.delegate = (id) appDelegate;
                [appDelegate.controller presentViewController:documentPicker animated:YES completion:nil];
            }
            [docTypes release];
        });
    }
}

void showFileSavePicker(char* mimes, char *exts) {
    @autoreleasepool {
        NSMutableArray *docTypes = [docTypesForMimeExts(mimes, exts) retain];

        NSURL *temporaryDirectoryURL = [NSURL fileURLWithPath: NSTemporaryDirectory() isDirectory: YES];
        NSURL *temporaryFileURL = [[temporaryDirectoryURL URLByAppendingPathComponent:@"filename"] retain];

        char* bytes = "\n";
        NSData *data = [NSData dataWithBytes:bytes length:1];
        [data writeToURL:temporaryFileURL atomically:YES];

        dispatch_async(dispatch_get_main_queue(), ^{
            GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
            if (appDelegate.controller != nil) {
                UIDocumentPickerViewController *documentPicker = [[[UIDocumentPickerViewController alloc]
                    initWithURL:temporaryFileURL inMode:UIDocumentPickerModeMoveToService] autorelease];
                documentPicker.delegate = (id) appDelegate;
                [appDelegate.controller presentViewController:documentPicker animated:YES completion:nil];
            }
            [temporaryFileURL release];
            [docTypes release];
        });
    }
}

void closeFileResource(void* urlPtr) {
    if (urlPtr == NULL) {
        return;
    }
    @autoreleasepool {
        NSURL* url = (NSURL*) urlPtr;
        [url stopAccessingSecurityScopedResource];
        [url release];
    }
}

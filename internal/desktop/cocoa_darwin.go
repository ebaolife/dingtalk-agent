//go:build darwin && cgo

package desktop

// The Cocoa side of the macOS desktop app: an NSWindow hosting a WKWebView,
// a menu bar icon, the main menu (so ⌘C/⌘V/⌘Q work) and the WebKit hooks a
// browser normally provides (confirm(), file pickers, downloads, new
// windows). The Go callbacks are in desktop_darwin.go.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=11.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -mmacosx-version-min=11.0
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdlib.h>

extern void goQuitRequested(void);
extern void goSetTheme(int dark, int r, int g, int b);

static NSString *const kBridgeJS =
	@"window.__openExternal=function(u){window.webkit.messageHandlers.openExternal.postMessage(String(u))};"
	@"window.__setTheme=function(d,r,g,b){window.webkit.messageHandlers.setTheme.postMessage([d?1:0,r|0,g|0,b|0])};";

@interface DTApp : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate,
	WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *webView;
@property(strong) NSStatusItem *statusItem;
@property(copy) NSString *url;
@property(copy) NSString *title;
@property BOOL terminatePending;
@end

static DTApp *gApp;

static NSColor *rgb(int r, int g, int b) {
	return [NSColor colorWithSRGBRed:r / 255.0 green:g / 255.0 blue:b / 255.0 alpha:1];
}

static BOOL isLocal(NSURL *u) {
	NSString *h = u.host.lowercaseString;
	return [h isEqualToString:@"127.0.0.1"] || [h isEqualToString:@"localhost"];
}

static void openInBrowser(NSURL *u) {
	if (u) [[NSWorkspace sharedWorkspace] openURL:u];
}

@implementation DTApp

- (void)applyTheme:(BOOL)dark r:(int)r g:(int)g b:(int)b {
	self.window.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
	self.window.backgroundColor = rgb(r, g, b);
}

- (void)showWindow:(id)sender {
	[NSApp activateIgnoringOtherApps:YES];
	if (self.window.miniaturized) [self.window deminiaturize:nil];
	[self.window makeKeyAndOrderFront:nil];
}

- (void)openInBrowser:(id)sender {
	openInBrowser([NSURL URLWithString:self.url]);
}

- (void)reloadPage:(id)sender {
	[self.webView reload];
}

// ---- app lifecycle

// Quitting (⌘Q, the menus, logout) goes through Go so the server can shut
// down cleanly; Go answers with dt_quit.
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
	if (self.terminatePending) return NSTerminateLater;
	self.terminatePending = YES;
	goQuitRequested();
	return NSTerminateLater;
}

// Clicking the Dock icon brings the hidden window back.
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
	[self showWindow:nil];
	return NO;
}

// Closing the window only hides it; the app keeps running in the menu bar.
- (BOOL)windowShouldClose:(NSWindow *)w {
	[w orderOut:nil];
	return NO;
}

// ---- page -> app messages

- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
	if ([m.name isEqualToString:@"openExternal"] && [m.body isKindOfClass:[NSString class]]) {
		openInBrowser([NSURL URLWithString:m.body]);
	} else if ([m.name isEqualToString:@"setTheme"] && [m.body isKindOfClass:[NSArray class]] && [m.body count] == 4) {
		NSArray *a = m.body;
		int d = [a[0] intValue], r = [a[1] intValue], g = [a[2] intValue], b = [a[3] intValue];
		[self applyTheme:d != 0 r:r g:g b:b];
		goSetTheme(d, r, g, b);
	}
}

// ---- navigation

- (void)webView:(WKWebView *)wv decidePolicyForNavigationAction:(WKNavigationAction *)a
	decisionHandler:(void (^)(WKNavigationActionPolicy))h {
	NSURL *u = a.request.URL;
	NSString *scheme = u.scheme.lowercaseString;
	BOOL web = [scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"];
	BOOL inner = [scheme isEqualToString:@"about"] || [scheme isEqualToString:@"data"] || [scheme isEqualToString:@"blob"];
	if ((web && !isLocal(u) && a.targetFrame.mainFrame) || (!web && !inner)) {
		openInBrowser(u); // other sites and mailto:, dingtalk: ... links
		h(WKNavigationActionPolicyCancel);
		return;
	}
	h(WKNavigationActionPolicyAllow);
}

// Responses the page cannot show (exports, attachments) are downloaded.
- (void)webView:(WKWebView *)wv decidePolicyForNavigationResponse:(WKNavigationResponse *)r
	decisionHandler:(void (^)(WKNavigationResponsePolicy))h {
	NSString *cd = nil;
	if ([r.response isKindOfClass:[NSHTTPURLResponse class]])
		cd = [(NSHTTPURLResponse *)r.response valueForHTTPHeaderField:@"Content-Disposition"];
	BOOL attachment = cd && [cd.lowercaseString hasPrefix:@"attachment"];
	if (r.forMainFrame && (attachment || !r.canShowMIMEType)) {
		if (@available(macOS 11.3, *)) {
			h(WKNavigationResponsePolicyDownload);
		} else {
			openInBrowser(r.response.URL);
			h(WKNavigationResponsePolicyCancel);
		}
		return;
	}
	h(WKNavigationResponsePolicyAllow);
}

- (void)webView:(WKWebView *)wv navigationResponse:(WKNavigationResponse *)r didBecomeDownload:(WKDownload *)d
	API_AVAILABLE(macos(11.3)) {
	d.delegate = self;
}

- (void)webView:(WKWebView *)wv navigationAction:(WKNavigationAction *)a didBecomeDownload:(WKDownload *)d
	API_AVAILABLE(macos(11.3)) {
	d.delegate = self;
}

// Downloads go to ~/Downloads under a free name, then are shown in Finder.
- (void)download:(WKDownload *)d decideDestinationUsingResponse:(NSURLResponse *)resp
	suggestedFilename:(NSString *)name completionHandler:(void (^)(NSURL *))h API_AVAILABLE(macos(11.3)) {
	NSFileManager *fm = [NSFileManager defaultManager];
	NSURL *dir = [[fm URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask] firstObject];
	NSString *base = name.length ? name.lastPathComponent : @"download";
	NSString *stem = base.stringByDeletingPathExtension, *ext = base.pathExtension;
	NSURL *dst = [dir URLByAppendingPathComponent:base];
	for (int i = 1; [fm fileExistsAtPath:dst.path] && i < 1000; i++) {
		NSString *n = [NSString stringWithFormat:@"%@ (%d)", stem, i];
		if (ext.length) n = [n stringByAppendingPathExtension:ext];
		dst = [dir URLByAppendingPathComponent:n];
	}
	objc_setAssociatedObject(d, "dst", dst, OBJC_ASSOCIATION_RETAIN);
	h(dst);
}

- (void)downloadDidFinish:(WKDownload *)d API_AVAILABLE(macos(11.3)) {
	NSURL *dst = objc_getAssociatedObject(d, "dst");
	if (dst) [[NSWorkspace sharedWorkspace] activateFileViewerSelectingURLs:@[ dst ]];
}

- (void)download:(WKDownload *)d didFailWithError:(NSError *)err resumeData:(NSData *)data API_AVAILABLE(macos(11.3)) {
	NSAlert *al = [NSAlert new];
	al.messageText = @"下载失败";
	al.informativeText = err.localizedDescription;
	[al beginSheetModalForWindow:self.window completionHandler:nil];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)wv {
	[wv reload];
}

// ---- browser UI the page relies on

// target=_blank links and window.open go to the default browser.
- (WKWebView *)webView:(WKWebView *)wv createWebViewWithConfiguration:(WKWebViewConfiguration *)c
	forNavigationAction:(WKNavigationAction *)a windowFeatures:(WKWindowFeatures *)f {
	openInBrowser(a.request.URL);
	return nil;
}

- (void)webView:(WKWebView *)wv runJavaScriptAlertPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(void))h {
	NSAlert *al = [NSAlert new];
	al.messageText = msg;
	[al addButtonWithTitle:@"好"];
	[al beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { h(); }];
}

- (void)webView:(WKWebView *)wv runJavaScriptConfirmPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(BOOL))h {
	NSAlert *al = [NSAlert new];
	al.messageText = msg;
	[al addButtonWithTitle:@"确定"];
	[al addButtonWithTitle:@"取消"];
	[al beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
		h(r == NSAlertFirstButtonReturn);
	}];
}

- (void)webView:(WKWebView *)wv runOpenPanelWithParameters:(WKOpenPanelParameters *)p
	initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))h {
	NSOpenPanel *op = [NSOpenPanel openPanel];
	op.canChooseFiles = YES;
	op.canChooseDirectories = NO;
	op.allowsMultipleSelection = p.allowsMultipleSelection;
	[op beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
		h(r == NSModalResponseOK ? op.URLs : nil);
	}];
}

@end

// ---- setup

static NSMenuItem *item(NSString *title, SEL action, NSString *key, id target) {
	NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key];
	it.target = target;
	return it;
}

static NSMenu *submenu(NSMenu *bar, NSString *title) {
	NSMenuItem *top = [NSMenuItem new];
	NSMenu *m = [[NSMenu alloc] initWithTitle:title];
	top.submenu = m;
	[bar addItem:top];
	return m;
}

static void buildMainMenu(DTApp *app) {
	NSMenu *bar = [NSMenu new];
	NSString *name = app.title;

	NSMenu *appMenu = submenu(bar, name);
	[appMenu addItem:item([@"隐藏" stringByAppendingString:name], @selector(hide:), @"h", nil)];
	NSMenuItem *others = item(@"隐藏其他", @selector(hideOtherApplications:), @"h", nil);
	others.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
	[appMenu addItem:others];
	[appMenu addItem:item(@"全部显示", @selector(unhideAllApplications:), @"", nil)];
	[appMenu addItem:[NSMenuItem separatorItem]];
	[appMenu addItem:item([@"退出" stringByAppendingString:name], @selector(terminate:), @"q", nil)];

	NSMenu *edit = submenu(bar, @"编辑");
	[edit addItem:item(@"撤销", @selector(undo:), @"z", nil)];
	NSMenuItem *redo = item(@"重做", @selector(redo:), @"z", nil);
	redo.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
	[edit addItem:redo];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItem:item(@"剪切", @selector(cut:), @"x", nil)];
	[edit addItem:item(@"拷贝", @selector(copy:), @"c", nil)];
	[edit addItem:item(@"粘贴", @selector(paste:), @"v", nil)];
	[edit addItem:item(@"全选", @selector(selectAll:), @"a", nil)];

	NSMenu *view = submenu(bar, @"显示");
	[view addItem:item(@"重新加载", @selector(reloadPage:), @"r", app)];
	[view addItem:item(@"在浏览器中打开", @selector(openInBrowser:), @"", app)];

	NSMenu *win = submenu(bar, @"窗口");
	[win addItem:item(@"关闭窗口", @selector(performClose:), @"w", nil)];
	[win addItem:item(@"最小化", @selector(performMiniaturize:), @"m", nil)];
	[win addItem:item(@"缩放", @selector(performZoom:), @"", nil)];
	[win addItem:[NSMenuItem separatorItem]];
	[win addItem:item(@"打开主界面", @selector(showWindow:), @"0", app)];
	NSApp.windowsMenu = win;

	NSApp.mainMenu = bar;
}

static void buildStatusItem(DTApp *app) {
	app.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
	NSImage *img = nil;
	if (@available(macOS 11.0, *))
		img = [NSImage imageWithSystemSymbolName:@"bubble.left.and.bubble.right" accessibilityDescription:app.title];
	if (img) {
		img.template = YES;
		app.statusItem.button.image = img;
	} else {
		app.statusItem.button.title = app.title;
	}
	app.statusItem.button.toolTip = app.title;
	NSMenu *m = [NSMenu new];
	[m addItem:item(@"打开主界面", @selector(showWindow:), @"", app)];
	[m addItem:item(@"在浏览器中打开", @selector(openInBrowser:), @"", app)];
	[m addItem:[NSMenuItem separatorItem]];
	NSMenuItem *quit = item(@"退出", @selector(terminate:), @"", nil);
	quit.toolTip = @"退出后不再定时同步和生成 AI 日报";
	[m addItem:quit];
	app.statusItem.menu = m;
}

static void buildWindow(DTApp *app, BOOL dark, int r, int g, int b) {
	NSRect screen = [NSScreen mainScreen].visibleFrame;
	CGFloat w = MIN(1280, screen.size.width * 0.9), h = MIN(860, screen.size.height * 0.9);
	NSWindow *win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, w, h)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
			NSWindowStyleMaskResizable
		backing:NSBackingStoreBuffered
		defer:NO];
	win.title = app.title;
	win.titlebarAppearsTransparent = YES; // the title bar takes the page color
	win.releasedWhenClosed = NO;
	win.minSize = NSMakeSize(720, 480);
	win.delegate = app;
	win.tabbingMode = NSWindowTabbingModeDisallowed;
	[win center];
	[win setFrameAutosaveName:@"DingTalkAgentMain"]; // restores the last size and position
	app.window = win;
	[app applyTheme:dark r:r g:g b:b];

	WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
	WKUserContentController *ucc = cfg.userContentController;
	[ucc addScriptMessageHandler:app name:@"openExternal"];
	[ucc addScriptMessageHandler:app name:@"setTheme"];
	[ucc addUserScript:[[WKUserScript alloc] initWithSource:kBridgeJS
		injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES]];
	WKWebView *wv = [[WKWebView alloc] initWithFrame:win.contentView.bounds configuration:cfg];
	wv.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	wv.navigationDelegate = app;
	wv.UIDelegate = app;
	[wv setValue:@NO forKey:@"drawsBackground"]; // no white flash before the page paints
	if (@available(macOS 13.3, *)) wv.inspectable = YES;
	win.contentView = wv;
	app.webView = wv;
}

static void dt_add_script(const char *js) {
	WKUserScript *s = [[WKUserScript alloc] initWithSource:[NSString stringWithUTF8String:js]
		injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES];
	[gApp.webView.configuration.userContentController addUserScript:s];
}

// dt_run builds the app and runs the event loop on the main thread until
// dt_quit stops it. start is either the page URL or, when html is set, a
// loading page shown until dt_navigate.
static void dt_run(const char *title, const char *url, const char *html, const char *js1, const char *js2,
	int dark, int r, int g, int b, const void *icon, int iconLen) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		gApp = [DTApp new];
		gApp.title = [NSString stringWithUTF8String:title];
		gApp.url = [NSString stringWithUTF8String:url];
		NSApp.delegate = gApp;
		// A bare binary (not an .app bundle) has no icon of its own.
		if (!NSBundle.mainBundle.bundleIdentifier && icon && iconLen > 0) {
			NSImage *img = [[NSImage alloc] initWithData:[NSData dataWithBytes:icon length:iconLen]];
			if (img) NSApp.applicationIconImage = img;
		}
		buildMainMenu(gApp);
		buildStatusItem(gApp);
		buildWindow(gApp, dark, r, g, b);
		dt_add_script(js1);
		dt_add_script(js2);
		if (html) {
			[gApp.webView loadHTMLString:[NSString stringWithUTF8String:html] baseURL:nil];
		} else {
			[gApp.webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:gApp.url]]];
		}
		[gApp.window makeKeyAndOrderFront:nil];
		[NSApp activateIgnoringOtherApps:YES];
	}
	[NSApp run];
	[[NSStatusBar systemStatusBar] removeStatusItem:gApp.statusItem];
}

static void dt_navigate(const char *url) {
	NSString *u = [NSString stringWithUTF8String:url];
	dispatch_async(dispatch_get_main_queue(), ^{
		[gApp.webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:u]]];
	});
}

// dt_eval shows the window and runs js in the page (used to open a route).
static void dt_eval(const char *js) {
	NSString *s = [NSString stringWithUTF8String:js];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!gApp) return;
		[gApp showWindow:nil];
		[gApp.webView evaluateJavaScript:s completionHandler:nil];
	});
}

static void dt_show(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gApp) [gApp showWindow:nil];
	});
}

// dt_quit ends the app: it completes a pending quit request (the process
// exits) or stops the event loop so dt_run returns.
static void dt_quit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gApp.terminatePending) {
			[NSApp replyToApplicationShouldTerminate:YES];
			return;
		}
		[NSApp stop:nil];
		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
			modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
		[NSApp postEvent:e atStart:YES];
	});
}

static int dt_system_dark(void) {
	NSString *s = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
	return [s caseInsensitiveCompare:@"Dark"] == NSOrderedSame;
}
*/
import "C"

import "unsafe"

func cocoaRun(title, url, html string, dark bool, bg [3]int) {
	cs := func(s string) *C.char { return C.CString(s) }
	ctitle, curl, js1, js2 := cs(title), cs(url), cs(openExternalJS), cs(themeJS)
	defer C.free(unsafe.Pointer(ctitle))
	defer C.free(unsafe.Pointer(curl))
	defer C.free(unsafe.Pointer(js1))
	defer C.free(unsafe.Pointer(js2))
	var chtml *C.char
	if html != "" {
		chtml = cs(html)
		defer C.free(unsafe.Pointer(chtml))
	}
	d := C.int(0)
	if dark {
		d = 1
	}
	icon := C.CBytes(iconICO)
	defer C.free(icon)
	C.dt_run(ctitle, curl, chtml, js1, js2, d, C.int(bg[0]), C.int(bg[1]), C.int(bg[2]), icon, C.int(len(iconICO)))
}

func cocoaNavigate(url string) {
	c := C.CString(url)
	defer C.free(unsafe.Pointer(c))
	C.dt_navigate(c) // copies the string before returning
}

// cocoaShowAndRun shows the window and runs js in the page.
func cocoaShowAndRun(js string) {
	c := C.CString(js)
	defer C.free(unsafe.Pointer(c))
	C.dt_eval(c) // copies the string before returning
}

func cocoaShow()            { C.dt_show() }
func cocoaQuit()            { C.dt_quit() }
func cocoaSystemDark() bool { return C.dt_system_dark() != 0 }

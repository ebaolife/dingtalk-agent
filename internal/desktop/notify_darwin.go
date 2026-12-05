//go:build darwin && cgo

package desktop

// Desktop notifications through UNUserNotificationCenter. It needs an app
// bundle (it identifies the sender by bundle ID): a bare binary falls back
// to osascript, whose notifications cannot open a page when clicked.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=11.0
#cgo LDFLAGS: -framework Foundation -framework UserNotifications -mmacosx-version-min=11.0
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#include <stdlib.h>

extern void goNotificationClicked(char *route);

@interface DTNotify : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation DTNotify
// Show banners while the app is in front too.
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
	willPresentNotification:(UNNotification *)notification
	withCompletionHandler:(void (^)(UNNotificationPresentationOptions))completionHandler {
	completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList |
		UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
	didReceiveNotificationResponse:(UNNotificationResponse *)response
	withCompletionHandler:(void (^)(void))completionHandler {
	NSString *route = response.notification.request.content.userInfo[@"route"];
	if ([response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier]) {
		goNotificationClicked((char *)(route ? route.UTF8String : ""));
	}
	completionHandler();
}
@end

static DTNotify *gNotify;

// dt_notify_init sets up the notification center and asks for permission
// (macOS shows the prompt once). It returns 0 outside an app bundle.
static int dt_notify_init(void) {
	if (!NSBundle.mainBundle.bundleIdentifier) return 0;
	gNotify = [DTNotify new];
	UNUserNotificationCenter *c = [UNUserNotificationCenter currentNotificationCenter];
	c.delegate = gNotify;
	[c requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
		completionHandler:^(BOOL granted, NSError *error) {
			if (error) NSLog(@"notification permission: %@", error);
		}];
	return 1;
}

static void dt_notify(const char *title, const char *body, const char *route) {
	UNMutableNotificationContent *n = [UNMutableNotificationContent new];
	n.title = [NSString stringWithUTF8String:title];
	n.body = [NSString stringWithUTF8String:body];
	n.sound = [UNNotificationSound defaultSound];
	n.userInfo = @{@"route" : [NSString stringWithUTF8String:route]};
	UNNotificationRequest *r = [UNNotificationRequest requestWithIdentifier:[NSUUID UUID].UUIDString
		content:n trigger:nil];
	[[UNUserNotificationCenter currentNotificationCenter] addNotificationRequest:r
		withCompletionHandler:^(NSError *error) {
			if (error) NSLog(@"notification: %@", error);
		}];
}
*/
import "C"

import (
	"log/slog"
	"os/exec"
	"sync"
	"unsafe"
)

var (
	notifyOnce   sync.Once
	notifyNative bool
)

// Notify shows a desktop notification; clicking it opens route (a hash
// route of the page, e.g. #/chat/<cid>) in the window.
func Notify(title, body, route string) {
	notifyOnce.Do(func() { notifyNative = C.dt_notify_init() != 0 })
	if !notifyNative {
		osascriptNotify(title, body)
		return
	}
	ct, cb, cr := C.CString(title), C.CString(body), C.CString(route)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cb))
	defer C.free(unsafe.Pointer(cr))
	C.dt_notify(ct, cb, cr)
}

func osascriptNotify(title, body string) {
	err := exec.Command("osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run", title, body).Run()
	if err != nil {
		slog.Warn("notification", "err", err)
	}
}

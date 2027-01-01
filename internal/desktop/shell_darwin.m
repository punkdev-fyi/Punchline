// macOS menu bar shell: NSStatusItem + NSMenu, Carbon hot keys, a temporary
// key-capture panel for rebinding and IOKit USB change notifications.
// Compiled with ARC.
// All state lives on the main thread; the logic stays in Go.

#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <IOKit/IOKitLib.h>
#import <ServiceManagement/ServiceManagement.h>
#include "shell_darwin.h"
#include "_cgo_export.h"

@interface PLDelegate : NSObject <NSApplicationDelegate, NSMenuDelegate, NSWindowDelegate>
@end

static PLDelegate *gDelegate;
static NSStatusItem *gItem;
static NSMenu *gMenu;
static NSPanel *gPanel;
static NSTextField *gPanelText;
static id gMonitor;
static int gCapturing;
static IONotificationPortRef gUSBPort;

@implementation PLDelegate
- (void)menuNeedsUpdate:(NSMenu *)menu {
	if (menu != gMenu) return;
	[menu removeAllItems];
	goBuildMenu((__bridge void *)menu);
}
- (void)menuAction:(NSMenuItem *)item {
	goMenuAction((int)item.tag);
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
	goTerminate(); // logout / restart / shutdown
	return NSTerminateNow;
}
- (void)windowDidResignKey:(NSNotification *)notification {
	if (gCapturing) goCaptureCancel();
}
- (BOOL)windowShouldClose:(NSWindow *)window {
	if (gCapturing) goCaptureCancel();
	return YES;
}
@end

static OSStatus hotKeyHandler(EventHandlerCallRef next, EventRef event, void *context) {
	EventHotKeyID hotKey;
	if (GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof hotKey, NULL, &hotKey) == noErr)
		goHotkey(hotKey.id);
	return noErr;
}

void pl_app_init(void) {
	[NSApplication sharedApplication];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]; // no Dock icon, even unbundled
	gDelegate = [PLDelegate new];
	[NSApp setDelegate:gDelegate];

	gItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
	gMenu = [[NSMenu alloc] initWithTitle:@""];
	gMenu.autoenablesItems = NO;
	gMenu.delegate = gDelegate;
	gItem.menu = gMenu;

	EventTypeSpec spec = {kEventClassKeyboard, kEventHotKeyPressed};
	InstallApplicationEventHandler(NewEventHandlerUPP(hotKeyHandler), 1, &spec, NULL, NULL);

	gMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
		if (!gCapturing) return event;
		if (!event.isARepeat) goCaptureKey(event.keyCode);
		return nil; // swallowed
	}];
}

void pl_app_run(void) {
	[NSApp run];
}

void pl_app_stop(void) {
	[gMenu cancelTrackingWithoutAnimation];
	if (gItem) {
		[[NSStatusBar systemStatusBar] removeStatusItem:gItem];
		gItem = nil;
	}
	[NSApp stop:nil];
	// stop: takes effect after the next event; post one so run returns now.
	NSEvent *wakeUp = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
	                           modifierFlags:0 timestamp:0 windowNumber:0 context:nil
	                                 subtype:0 data1:0 data2:0];
	[NSApp postEvent:wakeUp atStart:YES];
}

int pl_is_main(void) {
	return [NSThread isMainThread] ? 1 : 0;
}

// Work is queued on the main run loop in the common modes, so it also runs
// while the menu is open (event tracking mode), where the GCD main queue
// does not.
static void onMain(void (^block)(void)) {
	CFRunLoopRef mainLoop = CFRunLoopGetMain();
	CFRunLoopPerformBlock(mainLoop, kCFRunLoopCommonModes, block);
	CFRunLoopWakeUp(mainLoop);
}

void pl_dispatch_main(uintptr_t call, int wait) {
	if (wait && [NSThread isMainThread]) {
		goMainCall(call);
		return;
	}
	if (!wait) {
		onMain(^{ goMainCall(call); });
		return;
	}
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	onMain(^{
		goMainCall(call);
		dispatch_semaphore_signal(done);
	});
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
}

void pl_after(double seconds, int token) {
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(seconds * NSEC_PER_SEC)),
	               dispatch_get_global_queue(QOS_CLASS_USER_INTERACTIVE, 0), ^{
		onMain(^{ goTimer(token); });
	});
}

void pl_set_icon(const void *pixels, int sidePixels, double points, const char *tooltip) {
	if (!gItem) return;
	NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc]
		initWithBitmapDataPlanes:NULL pixelsWide:sidePixels pixelsHigh:sidePixels bitsPerSample:8 samplesPerPixel:4
		                hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace
		             bytesPerRow:sidePixels * 4 bitsPerPixel:32];
	memcpy(bitmap.bitmapData, pixels, (size_t)sidePixels * sidePixels * 4);
	bitmap.size = NSMakeSize(points, points);
	NSImage *image = [[NSImage alloc] initWithSize:NSMakeSize(points, points)];
	[image addRepresentation:bitmap];
	image.template = NO; // keep Thyme's colours
	gItem.button.image = image;
	gItem.button.toolTip = [NSString stringWithUTF8String:tooltip];
}

void pl_open_menu(void) {
	if (gItem) [gItem.button performClick:nil];
}

void *pl_menu_add(void *nativeMenu, int kind, const char *text, int checked, int disabled, int tag) {
	NSMenu *menu = (__bridge NSMenu *)nativeMenu;
	if (kind == 2) {
		[menu addItem:[NSMenuItem separatorItem]];
		return NULL;
	}
	NSMenuItem *entry = [[NSMenuItem alloc] initWithTitle:[NSString stringWithUTF8String:text]
	                                            action:NULL keyEquivalent:@""];
	entry.state = checked ? NSControlStateValueOn : NSControlStateValueOff;
	entry.enabled = !disabled;
	if (kind == 1) {
		entry.target = gDelegate;
		entry.action = @selector(menuAction:);
		entry.tag = tag;
	}
	[menu addItem:entry];
	if (kind == 3) {
		NSMenu *submenu = [[NSMenu alloc] initWithTitle:@""];
		submenu.autoenablesItems = NO;
		entry.submenu = submenu;
		return (__bridge void *)submenu; // owned by the item, which the menu owns
	}
	return NULL;
}

int pl_hotkey_register(int keycode, uint32_t id, void **reference) {
	EventHotKeyID hotKey = {'PNCH', id};
	EventHotKeyRef registered = NULL;
	OSStatus status = RegisterEventHotKey((UInt32)keycode, 0, hotKey, GetApplicationEventTarget(),
	                                  kEventHotKeyExclusive, &registered);
	*reference = registered;
	return (int)status;
}

void pl_hotkey_unregister(void *reference) {
	if (reference) UnregisterEventHotKey((EventHotKeyRef)reference);
}

void pl_capture_show(const char *title, const char *text) {
	if (!gPanel) {
		gPanel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, 400, 96)
		                                    styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable
		                                      backing:NSBackingStoreBuffered defer:NO];
		gPanel.releasedWhenClosed = NO;
		gPanel.hidesOnDeactivate = NO;
		gPanel.level = NSFloatingWindowLevel;
		gPanel.delegate = gDelegate;
		gPanelText = [NSTextField wrappingLabelWithString:@""];
		gPanelText.alignment = NSTextAlignmentCenter;
		gPanelText.font = [NSFont systemFontOfSize:15];
		gPanelText.frame = NSInsetRect(gPanel.contentView.bounds, 20, 18);
		gPanelText.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
		[gPanel.contentView addSubview:gPanelText];
	}
	gPanel.title = [NSString stringWithUTF8String:title];
	gPanelText.stringValue = [NSString stringWithUTF8String:text];
	[gPanel center];
	gCapturing = 1;
	[NSApp activate];
	[gPanel makeKeyAndOrderFront:nil];
}

void pl_capture_text(const char *text) {
	gCapturing = 0;
	if (gPanel) gPanelText.stringValue = [NSString stringWithUTF8String:text];
}

void pl_capture_close(void) {
	gCapturing = 0;
	if (gPanel && gPanel.visible) {
		[gPanel orderOut:nil];
		[NSApp hide:nil]; // hand focus back to the app the user was in
	}
}

void pl_alert(const char *title, const char *text) {
	CFOptionFlags response = 0;
	CFUserNotificationDisplayAlert(0, kCFUserNotificationStopAlertLevel, NULL, NULL, NULL,
		(__bridge CFStringRef)[NSString stringWithUTF8String:title],
		(__bridge CFStringRef)[NSString stringWithUTF8String:text],
		NULL, NULL, NULL, &response);
}

void pl_open_path(const char *path) {
	[[NSWorkspace sharedWorkspace] openURL:[NSURL fileURLWithPath:[NSString stringWithUTF8String:path]]];
}

int pl_login_item_refused(const char *launchAgentPath) {
	@autoreleasepool {
		NSURL *launchAgent = [NSURL fileURLWithPath:[NSString stringWithUTF8String:launchAgentPath]];
		return [SMAppService statusForLegacyURL:launchAgent] == SMAppServiceStatusRequiresApproval;
	}
}

void pl_open_login_items(void) { [SMAppService openSystemSettingsLoginItems]; }

static void drain(io_iterator_t services) {
	io_object_t service;
	while ((service = IOIteratorNext(services))) IOObjectRelease(service);
}

static void usbChanged(void *context, io_iterator_t services) {
	drain(services); // re-arms the notification
	goUSBChanged();
}

void pl_watch_usb(void) {
	if (gUSBPort) return;
	gUSBPort = IONotificationPortCreate(kIOMainPortDefault);
	CFRunLoopAddSource(CFRunLoopGetMain(), IONotificationPortGetRunLoopSource(gUSBPort), kCFRunLoopCommonModes);
	io_iterator_t added = 0, removed = 0;
	if (IOServiceAddMatchingNotification(gUSBPort, kIOFirstMatchNotification, IOServiceMatching("IOUSBHostDevice"),
	                                     usbChanged, NULL, &added) == KERN_SUCCESS)
		drain(added);
	if (IOServiceAddMatchingNotification(gUSBPort, kIOTerminatedNotification, IOServiceMatching("IOUSBHostDevice"),
	                                     usbChanged, NULL, &removed) == KERN_SUCCESS)
		drain(removed);
}

//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#import <dispatch/dispatch.h>

extern void goKerfMenuDispatch(int action, const char *arg);

@interface KerfMenuTarget : NSObject
- (void)onMenuItem:(id)sender;
@end

@implementation KerfMenuTarget
- (void)onMenuItem:(id)sender {
    NSMenuItem *item = (NSMenuItem *)sender;
    NSString *rep = (NSString *)[item representedObject];
    const char *arg = rep ? [rep UTF8String] : "";
    goKerfMenuDispatch((int)[item tag], arg);
}
@end

static KerfMenuTarget *gTarget = nil;

static NSMenuItem *addActionItem(NSMenu *menu, NSString *title, NSString *keyEq, NSEventModifierFlags mods, int tag, NSString *arg) {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title
                                                  action:@selector(onMenuItem:)
                                           keyEquivalent:keyEq];
    [item setKeyEquivalentModifierMask:mods];
    [item setTarget:gTarget];
    [item setTag:tag];
    if (arg != nil) {
        [item setRepresentedObject:arg];
    }
    [menu addItem:item];
    return item;
}

static void installMacMenuBar(const char **themes, int themeCount) {
    NSMutableArray<NSString *> *themeList = [NSMutableArray arrayWithCapacity:themeCount];
    for (int i = 0; i < themeCount; i++) {
        [themeList addObject:[NSString stringWithUTF8String:themes[i]]];
    }

    dispatch_async(dispatch_get_main_queue(), ^{
        if (gTarget == nil) {
            gTarget = [[KerfMenuTarget alloc] init];
        }
        NSMenu *menubar = [[NSMenu alloc] init];

        // 1. Application menu (Kerf)
        NSMenuItem *appItem = [[NSMenuItem alloc] init];
        [menubar addItem:appItem];
        NSMenu *appMenu = [[NSMenu alloc] initWithTitle:@"Kerf"];
        addActionItem(appMenu, @"Settings (config.toml)…", @",", NSEventModifierFlagCommand, 3, nil);
        [appMenu addItem:[NSMenuItem separatorItem]];
        [appMenu addItemWithTitle:@"Hide Kerf" action:@selector(hide:) keyEquivalent:@"h"];
        [appMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(appMenu, @"Quit Kerf", @"q", NSEventModifierFlagCommand, 18, nil);
        [appItem setSubmenu:appMenu];

        // 2. File menu
        NSMenuItem *fileItem = [[NSMenuItem alloc] init];
        [menubar addItem:fileItem];
        NSMenu *fileMenu = [[NSMenu alloc] initWithTitle:@"File"];
        addActionItem(fileMenu, @"Open File…", @"o", NSEventModifierFlagCommand, 1, nil);
        addActionItem(fileMenu, @"Open Folder…", @"o", NSEventModifierFlagCommand | NSEventModifierFlagShift, 2, nil);
        [fileMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(fileMenu, @"Reload Document", @"r", NSEventModifierFlagCommand, 5, nil);
        addActionItem(fileMenu, @"Close Tab", @"w", NSEventModifierFlagCommand, 4, nil);
        [fileItem setSubmenu:fileMenu];

        // 3. Edit menu (standard system Copy/Select All)
        NSMenuItem *editItem = [[NSMenuItem alloc] init];
        [menubar addItem:editItem];
        NSMenu *editMenu = [[NSMenu alloc] initWithTitle:@"Edit"];
        [editMenu addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
        [editMenu addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
        [editMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(editMenu, @"Find…", @"f", NSEventModifierFlagCommand, 12, nil);
        [editItem setSubmenu:editMenu];

        // 4. View menu
        NSMenuItem *viewItem = [[NSMenuItem alloc] init];
        [menubar addItem:viewItem];
        NSMenu *viewMenu = [[NSMenu alloc] initWithTitle:@"View"];
        addActionItem(viewMenu, @"Command Palette…", @"k", NSEventModifierFlagCommand, 13, nil);
        [viewMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(viewMenu, @"Styled View", @"1", NSEventModifierFlagCommand, 6, nil);
        addActionItem(viewMenu, @"Raw Markdown", @"2", NSEventModifierFlagCommand, 7, nil);
        addActionItem(viewMenu, @"Split View", @"3", NSEventModifierFlagCommand, 8, nil);
        [viewMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(viewMenu, @"Toggle File Drawer", @"b", NSEventModifierFlagCommand, 9, nil);
        addActionItem(viewMenu, @"Toggle TOC Outline", @"\\", NSEventModifierFlagCommand, 10, nil);
        addActionItem(viewMenu, @"Cycle Chrome Density", @"", 0, 11, nil);
        [viewMenu addItem:[NSMenuItem separatorItem]];
        addActionItem(viewMenu, @"Zoom In", @"+", NSEventModifierFlagCommand, 14, nil);
        addActionItem(viewMenu, @"Zoom Out", @"-", NSEventModifierFlagCommand, 15, nil);
        addActionItem(viewMenu, @"Reset Zoom", @"0", NSEventModifierFlagCommand, 16, nil);
        [viewItem setSubmenu:viewMenu];

        // 5. Theme menu
        NSMenuItem *themeItem = [[NSMenuItem alloc] init];
        [menubar addItem:themeItem];
        NSMenu *themeMenu = [[NSMenu alloc] initWithTitle:@"Theme"];
        for (NSString *t in themeList) {
            addActionItem(themeMenu, t, @"", 0, 17, t);
        }
        [themeItem setSubmenu:themeMenu];

        // 6. Window menu
        NSMenuItem *winItem = [[NSMenuItem alloc] init];
        [menubar addItem:winItem];
        NSMenu *winMenu = [[NSMenu alloc] initWithTitle:@"Window"];
        [winMenu addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
        [winMenu addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
        [winItem setSubmenu:winMenu];

        [NSApp setMainMenu:menubar];
        [NSApp setWindowsMenu:winMenu];
    });
}
*/
import "C"

import (
	"sync"
	"unsafe"
)

var (
	macMenuMu      sync.RWMutex
	macMenuHandler MenuHandler
)

//export goKerfMenuDispatch
func goKerfMenuDispatch(action C.int, arg *C.char) {
	macMenuMu.RLock()
	h := macMenuHandler
	macMenuMu.RUnlock()
	if h != nil {
		h(MenuEvent{
			Action: Action(action),
			Arg:    C.GoString(arg),
		})
	}
}

// InstallNativeMenu registers the native macOS Cocoa menu bar asynchronously on
// the main Cocoa queue so startup paint is never blocked.
func InstallNativeMenu(themeNames []string, handler MenuHandler) {
	macMenuMu.Lock()
	macMenuHandler = handler
	macMenuMu.Unlock()

	if len(themeNames) == 0 {
		C.installMacMenuBar(nil, 0)
		return
	}
	cNames := make([]*C.char, len(themeNames))
	for i, name := range themeNames {
		cNames[i] = C.CString(name)
	}
	defer func() {
		for _, p := range cNames {
			C.free(unsafe.Pointer(p))
		}
	}()
	C.installMacMenuBar((**C.char)(unsafe.Pointer(&cNames[0])), C.int(len(cNames)))
}

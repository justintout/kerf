#import <Cocoa/Cocoa.h>
#import <dispatch/dispatch.h>
#include <stdint.h>

static CGFloat kerfPrimaryScreenHeight(void) {
    NSArray<NSScreen *> *screens = [NSScreen screens];
    if (screens.count == 0) {
        return 0;
    }
    return screens[0].frame.size.height;
}

int kerfGetWindowBounds(uintptr_t viewPtr, double *x, double *y, double *w, double *h, double *scale, uint64_t *osWinID) {
    if (viewPtr == 0) {
        return 0;
    }
    NSView *view = (__bridge NSView *)(void *)viewPtr;
    NSWindow *win = [view window];
    if (win == nil) {
        return 0;
    }
    CGFloat primaryH = kerfPrimaryScreenHeight();
    NSRect inWin = [view convertRect:view.bounds toView:nil];
    NSRect scr = [win convertRectToScreen:inWin];
    *x = scr.origin.x;
    *y = primaryH - (scr.origin.y + scr.size.height);
    *w = scr.size.width;
    *h = scr.size.height;
    CGFloat sc = win.backingScaleFactor;
    *scale = sc > 0 ? sc : 1.0;
    NSInteger num = [win windowNumber];
    *osWinID = num > 0 ? (uint64_t)num : 0;
    return 1;
}

int kerfGetCursorAndTopWindow(double *x, double *y, uint64_t *topOSWinID) {
    NSPoint loc = [NSEvent mouseLocation];
    CGFloat primaryH = kerfPrimaryScreenHeight();
    *x = loc.x;
    *y = primaryH - loc.y;
    NSInteger topNum = [NSWindow windowNumberAtPoint:loc belowWindowWithWindowNumber:0];
    *topOSWinID = topNum > 0 ? (uint64_t)topNum : 0;
    return 1;
}

void kerfMoveWindowToTopLeft(uintptr_t viewPtr, double x, double y) {
    if (viewPtr == 0) {
        return;
    }
    void (^moveBlock)(void) = ^{
        NSView *view = (__bridge NSView *)(void *)viewPtr;
        NSWindow *win = [view window];
        if (win == nil) {
            return;
        }
        CGFloat primaryH = kerfPrimaryScreenHeight();
        [win setFrameTopLeftPoint:NSMakePoint(x, primaryH - y)];
    };
    if ([NSThread isMainThread]) {
        moveBlock();
    } else {
        dispatch_async(dispatch_get_main_queue(), moveBlock);
    }
}

void kerfRaiseWindow(uintptr_t viewPtr) {
    if (viewPtr == 0) {
        return;
    }
    void (^raiseBlock)(void) = ^{
        NSView *view = (__bridge NSView *)(void *)viewPtr;
        NSWindow *win = [view window];
        if (win == nil) {
            return;
        }
        [win makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
    };
    if ([NSThread isMainThread]) {
        raiseBlock();
    } else {
        dispatch_async(dispatch_get_main_queue(), raiseBlock);
    }
}

//go:build ((linux && !android) || freebsd || openbsd) && !nox11

package ui

/*
#cgo freebsd openbsd CFLAGS: -I/usr/X11R6/include -I/usr/local/include
#cgo freebsd openbsd LDFLAGS: -L/usr/X11R6/lib -L/usr/local/lib -lX11
#cgo linux pkg-config: x11

#include <X11/Xlib.h>
#include <stdint.h>

static int kerfX11WindowBounds(uintptr_t dpyPtr, uintptr_t winID, double *x, double *y, double *w, double *h) {
    if (dpyPtr == 0 || winID == 0) {
        return 0;
    }
    Display *dpy = (Display *)dpyPtr;
    Window win = (Window)winID;
    XWindowAttributes attr;
    if (!XGetWindowAttributes(dpy, win, &attr)) {
        return 0;
    }
    Window root = DefaultRootWindow(dpy);
    Window child = None;
    int rx = 0, ry = 0;
    if (!XTranslateCoordinates(dpy, win, root, 0, 0, &rx, &ry, &child)) {
        return 0;
    }
    *x = (double)rx;
    *y = (double)ry;
    *w = (double)attr.width;
    *h = (double)attr.height;
    return 1;
}

static int kerfX11Cursor(uintptr_t dpyPtr, double *x, double *y) {
    if (dpyPtr == 0) {
        return 0;
    }
    Display *dpy = (Display *)dpyPtr;
    Window root = DefaultRootWindow(dpy);
    Window retRoot = None, retChild = None;
    int rx = 0, ry = 0, wx = 0, wy = 0;
    unsigned int mask = 0;
    if (!XQueryPointer(dpy, root, &retRoot, &retChild, &rx, &ry, &wx, &wy, &mask)) {
        return 0;
    }
    *x = (double)rx;
    *y = (double)ry;
    return 1;
}

static void kerfX11MoveWindow(uintptr_t dpyPtr, uintptr_t winID, int x, int y) {
    if (dpyPtr == 0 || winID == 0) {
        return;
    }
    Display *dpy = (Display *)dpyPtr;
    XMoveWindow(dpy, (Window)winID, x, y);
    XFlush(dpy);
}

static void kerfX11RaiseWindow(uintptr_t dpyPtr, uintptr_t winID) {
    if (dpyPtr == 0 || winID == 0) {
        return;
    }
    Display *dpy = (Display *)dpyPtr;
    XRaiseWindow(dpy, (Window)winID);
    XFlush(dpy);
}
*/
import "C"

import (
	"sync/atomic"

	"gioui.org/app"
)

const platformQuerySiblingBoundsOnMain = false

var lastX11Display atomic.Uintptr

func platformCaptureViewHandle(ev app.ViewEvent) nativeWindowHandle {
	if xv, ok := ev.(app.X11ViewEvent); ok && xv.Valid() {
		dpy := uintptr(xv.Display)
		lastX11Display.Store(dpy)
		return nativeWindowHandle{handle: xv.Window, display: dpy, valid: true}
	}
	return nativeWindowHandle{}
}

func platformQueryWindowBounds(h nativeWindowHandle) screenRect {
	if !h.valid || h.display == 0 || h.handle == 0 {
		return screenRect{}
	}
	var x, y, w, ht C.double
	if C.kerfX11WindowBounds(C.uintptr_t(h.display), C.uintptr_t(h.handle), &x, &y, &w, &ht) == 0 {
		return screenRect{}
	}
	return screenRect{
		OSWindowID: uint64(h.handle),
		X:          float64(x),
		Y:          float64(y),
		W:          float64(w),
		H:          float64(ht),
		Scale:      1.0,
		Valid:      true,
	}
}

func platformQueryCursor() (sx, sy float64, topOSWinID uint64, ok bool) {
	dpy := lastX11Display.Load()
	if dpy == 0 {
		return 0, 0, 0, false
	}
	var x, y C.double
	if C.kerfX11Cursor(C.uintptr_t(dpy), &x, &y) == 0 {
		return 0, 0, 0, false
	}
	return float64(x), float64(y), 0, true
}

func platformMoveWindow(h nativeWindowHandle, sx, sy float64) {
	if !h.valid || h.display == 0 || h.handle == 0 {
		return
	}
	C.kerfX11MoveWindow(C.uintptr_t(h.display), C.uintptr_t(h.handle), C.int(sx), C.int(sy))
}

func platformRaiseWindow(h nativeWindowHandle) {
	if !h.valid || h.display == 0 || h.handle == 0 {
		return
	}
	C.kerfX11RaiseWindow(C.uintptr_t(h.display), C.uintptr_t(h.handle))
}

//go:build darwin

package ui

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdint.h>

extern int kerfGetWindowBounds(uintptr_t viewPtr, double *x, double *y, double *w, double *h, double *scale, uint64_t *osWinID);
extern int kerfGetCursorAndTopWindow(double *x, double *y, uint64_t *topOSWinID);
extern void kerfMoveWindowToTopLeft(uintptr_t viewPtr, double x, double y);
extern void kerfRaiseWindow(uintptr_t viewPtr);
*/
import "C"

import "gioui.org/app"

const platformQuerySiblingBoundsOnMain = true

func platformCaptureViewHandle(ev app.ViewEvent) nativeWindowHandle {
	if av, ok := ev.(app.AppKitViewEvent); ok && av.Valid() {
		return nativeWindowHandle{handle: av.View, valid: true}
	}
	return nativeWindowHandle{}
}

// platformQueryWindowBounds must be called on the main Cocoa thread (via Window.Run).
func platformQueryWindowBounds(h nativeWindowHandle) screenRect {
	if !h.valid || h.handle == 0 {
		return screenRect{}
	}
	var x, y, w, ht, sc C.double
	var winID C.uint64_t
	if C.kerfGetWindowBounds(C.uintptr_t(h.handle), &x, &y, &w, &ht, &sc, &winID) == 0 {
		return screenRect{}
	}
	return screenRect{
		OSWindowID: uint64(winID),
		X:          float64(x),
		Y:          float64(y),
		W:          float64(w),
		H:          float64(ht),
		Scale:      float64(sc),
		Valid:      true,
	}
}

// platformQueryCursor must be called on the main Cocoa thread (via Window.Run).
func platformQueryCursor() (sx, sy float64, topOSWinID uint64, ok bool) {
	var x, y C.double
	var top C.uint64_t
	if C.kerfGetCursorAndTopWindow(&x, &y, &top) == 0 {
		return 0, 0, 0, false
	}
	return float64(x), float64(y), uint64(top), true
}

func platformMoveWindow(h nativeWindowHandle, sx, sy float64) {
	if !h.valid || h.handle == 0 {
		return
	}
	C.kerfMoveWindowToTopLeft(C.uintptr_t(h.handle), C.double(sx), C.double(sy))
}

func platformRaiseWindow(h nativeWindowHandle) {
	if !h.valid || h.handle == 0 {
		return
	}
	C.kerfRaiseWindow(C.uintptr_t(h.handle))
}

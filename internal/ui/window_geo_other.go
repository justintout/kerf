//go:build !darwin && !windows && (!linux || android || nox11)

package ui

import "gioui.org/app"

const platformQuerySiblingBoundsOnMain = false

func platformCaptureViewHandle(ev app.ViewEvent) nativeWindowHandle {
	return nativeWindowHandle{}
}

func platformQueryWindowBounds(h nativeWindowHandle) screenRect {
	return screenRect{}
}

func platformQueryCursor() (sx, sy float64, topOSWinID uint64, ok bool) {
	return 0, 0, 0, false
}

func platformMoveWindow(h nativeWindowHandle, sx, sy float64) {}

func platformRaiseWindow(h nativeWindowHandle) {}

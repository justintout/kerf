package ui

import "gioui.org/app"

// screenRect describes a window's content area in OS screen coordinates.
// Scale converts OS screen units to Gio local physical pixels (backingScaleFactor on macOS, 1 on Win/X11).
type screenRect struct {
	OSWindowID uint64
	X, Y, W, H float64
	Scale      float64
	Valid      bool
}

func (r screenRect) contains(sx, sy float64) bool {
	return r.Valid && r.W > 0 && r.H > 0 && sx >= r.X && sx <= r.X+r.W && sy >= r.Y && sy <= r.Y+r.H
}

func (r screenRect) screenToLocal(sx, sy float64) (float64, float64) {
	sc := r.Scale
	if sc <= 0 {
		sc = 1
	}
	return (sx - r.X) * sc, (sy - r.Y) * sc
}

func (r screenRect) localToScreen(lx, ly float64) (float64, float64) {
	sc := r.Scale
	if sc <= 0 {
		sc = 1
	}
	return r.X + lx/sc, r.Y + ly/sc
}

// nativeWindowHandle stores OS window handles captured from app.ViewEvent.
type nativeWindowHandle struct {
	handle  uintptr // NSView* on macOS, HWND on Windows, Window on X11
	display uintptr // Display* on X11
	valid   bool
}

func captureViewHandle(ev app.ViewEvent) nativeWindowHandle {
	return platformCaptureViewHandle(ev)
}

//go:build windows

package ui

import (
	"syscall"
	"unsafe"

	"gioui.org/app"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procClientToScreen      = user32.NewProc("ClientToScreen")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procWindowFromPoint     = user32.NewProc("WindowFromPoint")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsWindow            = user32.NewProc("IsWindow")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

const (
	platformQuerySiblingBoundsOnMain = true

	gaRoot        = 2
	swpNoSize     = 0x0001
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
)

func platformCaptureViewHandle(ev app.ViewEvent) nativeWindowHandle {
	if wv, ok := ev.(app.Win32ViewEvent); ok && wv.Valid() {
		return nativeWindowHandle{handle: wv.HWND, valid: true}
	}
	return nativeWindowHandle{}
}

func platformQueryWindowBounds(h nativeWindowHandle) screenRect {
	if !h.valid || h.handle == 0 {
		return screenRect{}
	}
	if ok, _, _ := procIsWindow.Call(h.handle); ok == 0 {
		return screenRect{}
	}
	var rc winRect
	if ok, _, _ := procGetClientRect.Call(h.handle, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return screenRect{}
	}
	tl := winPoint{X: rc.Left, Y: rc.Top}
	br := winPoint{X: rc.Right, Y: rc.Bottom}
	procClientToScreen.Call(h.handle, uintptr(unsafe.Pointer(&tl)))
	procClientToScreen.Call(h.handle, uintptr(unsafe.Pointer(&br)))
	return screenRect{
		OSWindowID: uint64(h.handle),
		X:          float64(tl.X),
		Y:          float64(tl.Y),
		W:          float64(br.X - tl.X),
		H:          float64(br.Y - tl.Y),
		Scale:      1.0,
		Valid:      br.X > tl.X && br.Y > tl.Y,
	}
}

func platformQueryCursor() (sx, sy float64, topOSWinID uint64, ok bool) {
	var pt winPoint
	if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return 0, 0, 0, false
	}
	packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	hwnd, _, _ := procWindowFromPoint.Call(packed)
	if hwnd != 0 {
		if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); root != 0 {
			hwnd = root
		}
	}
	return float64(pt.X), float64(pt.Y), uint64(hwnd), true
}

func platformMoveWindow(h nativeWindowHandle, sx, sy float64) {
	if !h.valid || h.handle == 0 {
		return
	}
	procSetWindowPos.Call(h.handle, 0, uintptr(int32(sx)), uintptr(int32(sy)), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

func platformRaiseWindow(h nativeWindowHandle) {
	if !h.valid || h.handle == 0 {
		return
	}
	procSetForegroundWindow.Call(h.handle)
}

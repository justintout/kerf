//go:build darwin

package platform

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

extern void installMacMenuBar(const char **themes, int themeCount);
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
		// Copy arg before returning to Objective-C and dispatch off the Cocoa main
		// thread so Gio's Window.Invalidate never runs re-entrantly inside a menu callback.
		ev := MenuEvent{
			Action: Action(action),
			Arg:    C.GoString(arg),
		}
		go h(ev)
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

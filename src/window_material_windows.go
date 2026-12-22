//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

// A material window's frame is extended over its whole client area by MyGo.
// With a hidden title bar and the app drawing its own window controls, the
// extended frame also gives Windows a top to paint its caption buttons in:
// the transparent header lets them show through, and hovering the close control
// exposes the system's native close highlight. Extending the frame from the
// bottom instead covers the same client area while leaving Windows no top to
// draw those buttons in, as MyGo already does for frameless and maximized
// windows. The window keeps its style for snapping, resizing and its system
// menu, and the material still shows behind the whole view.
type materialMargins struct {
	Left, Right, Top, Bottom int32
}

type materialClientRect struct {
	Left, Top, Right, Bottom int32
}

var (
	materialUser32 = syscall.NewLazyDLL("user32.dll")
	materialDwm    = syscall.NewLazyDLL("dwmapi.dll")

	procMaterialGetClientRect         = materialUser32.NewProc("GetClientRect")
	procMaterialExtendFrameIntoClient = materialDwm.NewProc("DwmExtendFrameIntoClientArea")
)

func hideNativeCaptionButtons(w *mygo.Window, custom bool, material string) {
	if w == nil || !custom || material == "" {
		return
	}
	hwnd := w.NativeHandle()
	if hwnd == 0 {
		return
	}
	apply := func() {
		var r materialClientRect
		if ok, _, _ := procMaterialGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
			return
		}
		if r.Bottom <= r.Top {
			return
		}
		m := materialMargins{Bottom: r.Bottom - r.Top}
		procMaterialExtendFrameIntoClient.Call(hwnd, uintptr(unsafe.Pointer(&m)))
	}
	apply()
	w.OnResize(apply)
}

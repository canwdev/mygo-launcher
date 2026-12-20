//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

// The system menu of a window: GetSystemMenu returns the menu Windows gives a
// window for Alt+Space and the title bar icon. The view opens it at the
// pointer for a click on its icon or a right click on the title bar, and sends
// the chosen command back as WM_SYSCOMMAND, so move, size, minimize, maximize
// and close behave as the system's own.
const (
	gwlFrameStyle      = ^uintptr(15) // GWL_STYLE (-16)
	wsMinimizeBoxStyle = 0x00020000
	wsMaximizeBoxStyle = 0x00010000
	wsThickFrameStyle  = 0x00040000

	wmSysCommand = 0x0112
	wmInitMenu   = 0x0116
	wmNull       = 0x0000

	scSize      = 0xF000
	scMove      = 0xF010
	scMinimize  = 0xF020
	scMaximize  = 0xF030
	scClose     = 0xF060
	scRestore   = 0xF120
	mfByCommand = 0x00000000
	mfEnabled   = 0x00000000
	mfGrayed    = 0x00000001
	mfDisabled  = 0x00000002
)

var (
	frameUser32 = syscall.NewLazyDLL("user32.dll")

	procGetSystemMenu          = frameUser32.NewProc("GetSystemMenu")
	procEnableMenuItem         = frameUser32.NewProc("EnableMenuItem")
	procSendMessageW           = frameUser32.NewProc("SendMessageW")
	procPostMessageW           = frameUser32.NewProc("PostMessageW")
	procIsZoomedFrame          = frameUser32.NewProc("IsZoomed")
	procGetWindowLongFrame     = frameUser32.NewProc("GetWindowLongW")
	procSetForegroundWindowFrm = frameUser32.NewProc("SetForegroundWindow")
)

// showSystemMenu shows the window's native system menu at the pointer. On
// other platforms it does nothing.
func showSystemMenu(w *mygo.Window) {
	if w == nil {
		return
	}
	hwnd := w.NativeHandle()
	if hwnd == 0 {
		return
	}
	menu, _, _ := procGetSystemMenu.Call(hwnd, 0)
	if menu == 0 {
		return
	}
	procSetForegroundWindowFrm.Call(hwnd)
	// Let DefWindowProc bring the items' state up to date as it does when the
	// system opens the menu from the title bar, then apply the window's own
	// constraints (a settings window has no minimize or maximize; a tray-only
	// window has no minimize).
	procSendMessageW.Call(hwnd, wmInitMenu, menu, 0)
	style, _, _ := procGetWindowLongFrame.Call(hwnd, gwlFrameStyle)
	zoomed, _, _ := procIsZoomedFrame.Call(hwnd)
	isZoomed := zoomed != 0
	enable := func(id uintptr, on bool) {
		flags := uintptr(mfByCommand | mfEnabled)
		if !on {
			flags = mfByCommand | mfGrayed | mfDisabled
		}
		procEnableMenuItem.Call(menu, id, flags)
	}
	enable(scRestore, isZoomed)
	enable(scMove, !isZoomed)
	enable(scSize, !isZoomed && style&wsThickFrameStyle != 0)
	enable(scMinimize, style&wsMinimizeBoxStyle != 0)
	enable(scMaximize, !isZoomed && style&wsMaximizeBoxStyle != 0)
	enable(scClose, true)

	var pt cursorPoint
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if r == 0 {
		return
	}
	cmd, _, _ := procTrackPopupMenuEx.Call(menu, tpmReturnCmd|tpmRightButton,
		uintptr(int(pt.X)), uintptr(int(pt.Y)), hwnd, 0)
	if cmd != 0 {
		lparam := uintptr(uint16(pt.X)) | uintptr(uint16(pt.Y))<<16
		procPostMessageW.Call(hwnd, wmSysCommand, cmd, lparam)
	}
	// TrackPopupMenuEx asks for this so the menu dismisses cleanly if the
	// pointer moves over other windows while it shows.
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

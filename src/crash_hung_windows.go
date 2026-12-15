//go:build windows

package main

import (
	"os"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	procIsHungAppWindow = syscall.NewLazyDLL("user32.dll").NewProc("IsHungAppWindow")

	// One permanent callback slot, as with the window scanner: Windows never
	// lets Go reuse a syscall callback slot.
	crashHungMu       sync.Mutex
	crashHungPID      uint32
	crashHungFound    bool
	crashHungCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid); err != nil || pid != crashHungPID {
			return 1
		}
		if r, _, _ := procIsHungAppWindow.Call(hwnd); r != 0 {
			crashHungFound = true
			return 0
		}
		return 1
	})
)

// processWindowHung reports whether Windows considers any top-level window of
// this process unresponsive. IsHungAppWindow keeps native menus and dialogs
// that pump their own messages from counting as a hang, unlike a main-thread
// heartbeat would.
func processWindowHung() bool {
	crashHungMu.Lock()
	defer crashHungMu.Unlock()
	crashHungPID = uint32(os.Getpid())
	crashHungFound = false
	_ = windows.EnumWindows(crashHungCallback, nil)
	return crashHungFound
}

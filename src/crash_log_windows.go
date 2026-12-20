//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// openCrashLogFile creates or opens path for appending, allowing the file to be
// deleted while the Go runtime still holds its duplicated crash-output handle:
// a normal quit removes an empty file before the process exits.
func openCrashLogFile(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p,
		windows.FILE_APPEND_DATA,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

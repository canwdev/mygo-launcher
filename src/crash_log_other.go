//go:build !windows

package main

import "os"

// openCrashLogFile creates or opens path for appending. On Unix a file can be
// removed while the runtime still holds its duplicated crash-output handle.
func openCrashLogFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
}

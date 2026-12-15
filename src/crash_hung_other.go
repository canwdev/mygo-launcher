//go:build !windows

package main

// processWindowHung reports whether a window of this process is hung; only
// Windows has a system check for it, and the stub build needs none.
func processWindowHung() bool { return false }

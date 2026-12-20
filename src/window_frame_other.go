//go:build !windows

package main

import "github.com/egoist/mygo"

// showSystemMenu shows the window's native system menu; other platforms have
// no Windows system menu to open.
func showSystemMenu(*mygo.Window) {}

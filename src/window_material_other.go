//go:build !windows

package main

import "github.com/egoist/mygo"

// hideNativeCaptionButtons has no system caption buttons to hide on platforms
// other than Windows.
func hideNativeCaptionButtons(*mygo.Window, bool, string) {}

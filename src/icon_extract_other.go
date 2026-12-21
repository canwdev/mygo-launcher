//go:build !windows

package main

// extractIconResource reads icons out of Windows files; there are none.
func extractIconResource(string, int, int) []byte { return nil }

// resolveIconPath resolves an App Execution Alias on Windows; elsewhere it is
// the path itself.
func resolveIconPath(path string) string { return path }

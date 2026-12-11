//go:build !windows

package streams

// ListWindows enumerates capturable windows; only implemented on Windows
// (gdigrab). Returns nil elsewhere.
func ListWindows() []string { return nil }

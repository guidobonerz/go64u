//go:build windows

package streams

import (
	"sort"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
)

// A single persistent callback is reused for every enumeration. syscall.NewCallback
// allocations are never freed, so creating one per call would leak.
var (
	winEnumMu     sync.Mutex
	winEnumTitles []string
	winEnumCb     = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
			return 1 // continue enumeration
		}
		n, _, _ := procGetWindowTextLengthW.Call(hwnd)
		if n == 0 {
			return 1
		}
		buf := make([]uint16, n+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
		if title := syscall.UTF16ToString(buf); title != "" {
			winEnumTitles = append(winEnumTitles, title)
		}
		return 1
	})
)

// ListWindows returns the titles of visible top-level windows, sorted and
// de-duplicated. These are the values usable as a gdigrab "title=..." source.
//
// IMPORTANT: GetWindowText sends a synchronous WM_GETTEXT to same-process
// windows, which re-enters the message loop. Never call this from the UI/event
// thread — run it on a separate goroutine.
func ListWindows() []string {
	winEnumMu.Lock()
	defer winEnumMu.Unlock()

	winEnumTitles = winEnumTitles[:0]
	procEnumWindows.Call(winEnumCb, 0)

	titles := make([]string, len(winEnumTitles))
	copy(titles, winEnumTitles)
	sort.Strings(titles)

	out := titles[:0]
	var prev string
	for i, t := range titles {
		if i == 0 || t != prev {
			out = append(out, t)
			prev = t
		}
	}
	return out
}

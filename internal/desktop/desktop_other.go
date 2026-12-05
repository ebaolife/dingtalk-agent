//go:build !windows && !(darwin && cgo)

package desktop

import (
	"fmt"
	"os"
)

// Supported reports whether this build can show a native window.
func Supported() bool { return false }

// Prepare is a no-op here and reports false: the terminal is kept.
func Prepare() bool { return false }

func AllowForeground()   {}
func OpenBrowser(string) {}
func Show()              {}
func Quit()              {}

// RequestFullDiskAccess is macOS only.
func RequestFullDiskAccess() {}

// Run is not supported here; it returns immediately.
func Run(Options) {}

func MessageBox(title, text string, isError bool) { fmt.Fprintln(os.Stderr, title+":", text) }

// Notify is a no-op: without a window the web page shows notifications.
func Notify(title, body, route string) {}

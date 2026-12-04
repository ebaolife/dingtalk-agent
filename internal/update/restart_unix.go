//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// Restart starts the (updated) program. It only returns nil when the caller
// should exit for the new program to take over.
//
// A plain executable replaces the current process (same PID, arguments and
// environment); listening sockets are close-on-exec, so the new program can
// bind the same port. A macOS app bundle is launched anew through
// LaunchServices instead, so it starts as a proper app (Dock icon, menu bar);
// it waits for this process to release the port.
func Restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if bundle := appBundle(exe); bundle != "" && runtime.GOOS == "darwin" {
		args := append([]string{"-n", bundle, "--env", RestartEnv + "=1"}, "--args")
		args = append(args, os.Args[1:]...)
		return exec.Command("open", args...).Run()
	}
	return syscall.Exec(exe, os.Args, append(os.Environ(), RestartEnv+"=1"))
}

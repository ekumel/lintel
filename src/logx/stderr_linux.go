//go:build linux

package logx

import (
	"os"
	"syscall"
)

// redirectStderr points the process stderr at f so C library warnings and the
// Go runtime's fatal-signal traceback land in the log file too.
func redirectStderr(f *os.File) error {
	return syscall.Dup2(int(f.Fd()), int(os.Stderr.Fd()))
}

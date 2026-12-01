// Package logx is lintel's logging layer. It adds severity levels, an optional
// log file, a bounded in-memory history and a crash dump that is written when
// the process dies from a fatal signal.
//
// The history keeps the latest lines even when the level filters them, so a
// release build running at the default warn level still has the debug trail
// of the seconds before a crash.
package logx

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Level is how severe a log line is.
type Level int

// The levels from most to least verbose.
const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

const (
	// historySize bounds the crash trail kept in memory.
	historySize = 256

	// crashTimeout is how long the crash dump waits for the log lock before
	// it writes what it has and exits anyway.
	crashTimeout = 200 * time.Millisecond

	// timeLayout stamps every line with milliseconds and the local offset.
	timeLayout = "2006-01-02T15:04:05.000Z07:00"
)

var levelNames = [...]string{"DEBUG", "INFO", "WARN", "ERROR", "FATAL"}

var (
	mu       sync.Mutex
	level    = LevelWarn
	out      = os.Stderr
	file     *os.File
	history  []string
	inited   bool
	crashRun sync.Once
)

// Init reads LINTEL_LOG_LEVEL and LINTEL_LOG_FILE. It is safe to call more
// than once; only the first call configures the logger.
func Init() {
	mu.Lock()
	defer mu.Unlock()
	if inited {
		return
	}
	inited = true
	if lvl, ok := parseLevel(os.Getenv("LINTEL_LOG_LEVEL")); ok {
		level = lvl
	}
	path := os.Getenv("LINTEL_LOG_FILE")
	if path == "" {
		return
	}
	f, err := openFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lintel: 日志文件 %s: %v，改用 stderr\n", path, err)
		return
	}
	file = f
	out = f
	// Mirror the process stderr into the file so the Go runtime traceback of
	// a fatal signal and C library warnings are captured as well.
	_ = redirectStderr(f)
}

// Close flushes and closes the log file, if one is open.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
		out = os.Stderr
	}
}

// Debugf logs a line only when the level is debug.
func Debugf(format string, args ...any) { logf(LevelDebug, format, args...) }

// Infof logs a line only when the level is info or lower.
func Infof(format string, args ...any) { logf(LevelInfo, format, args...) }

// Warnf logs a line at the default level and above.
func Warnf(format string, args ...any) { logf(LevelWarn, format, args...) }

// Errorf logs a line that reports a failed operation.
func Errorf(format string, args ...any) { logf(LevelError, format, args...) }

// Fatalf logs the last line and exits, like log.Fatalf.
func Fatalf(format string, args ...any) {
	logf(LevelFatal, format, args...)
	os.Exit(1)
}

// InstallCrashHandler makes fatal signals write the history and every
// goroutine stack to a crash file before the process exits. The signal
// handlers are installed once.
func InstallCrashHandler() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGSEGV, syscall.SIGABRT, syscall.SIGBUS,
		syscall.SIGILL, syscall.SIGFPE)
	go func() {
		sig, ok := <-ch
		if !ok {
			return
		}
		crashRun.Do(func() {
			path, err := writeCrash(signalName(sig))
			if err != nil {
				fmt.Fprintf(os.Stderr, "lintel: 崩溃日志: %v\n", err)
				return
			}
			fmt.Fprintf(os.Stderr, "lintel: 崩溃日志已写入 %s\n", path)
		})
		code := 1
		if s, ok := sig.(syscall.Signal); ok {
			code = 128 + int(s)
		}
		os.Exit(code)
	}()
}

// logf formats a line, records it and writes it when its level passes.
func logf(l Level, format string, args ...any) {
	emit(l, fmt.Sprintf(format, args...))
}

func emit(l Level, msg string) {
	mu.Lock()
	defer mu.Unlock()
	line := time.Now().Format(timeLayout) + " " + levelNames[l] + " " + msg
	history = append(history, line)
	if len(history) > historySize {
		history = history[len(history)-historySize:]
	}
	if l < level {
		return
	}
	fmt.Fprintln(out, line)
}

// parseLevel accepts the level names people type in an environment variable.
func parseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug, true
	case "info":
		return LevelInfo, true
	case "warn", "warning":
		return LevelWarn, true
	case "error":
		return LevelError, true
	}
	return LevelWarn, false
}

// openFile creates the parent directory and appends to path.
func openFile(path string) (*os.File, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
}

// crashPath names the crash file next to LINTEL_LOG_FILE or in the state
// directory.
func crashPath() string {
	stamp := time.Now().Format("20060102T150405")
	if path := os.Getenv("LINTEL_LOG_FILE"); path != "" {
		return path + ".crash-" + stamp
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			base = os.TempDir()
		} else {
			base = filepath.Join(home, ".local", "state")
		}
	}
	return filepath.Join(base, "lintel", "crash-"+stamp+".log")
}

// signalName describes a fatal signal for the crash dump header.
func signalName(sig os.Signal) string {
	if s, ok := sig.(syscall.Signal); ok {
		switch s {
		case syscall.SIGSEGV:
			return "segmentation fault"
		case syscall.SIGABRT:
			return "abort signal"
		case syscall.SIGBUS:
			return "bus error"
		case syscall.SIGILL:
			return "illegal instruction"
		case syscall.SIGFPE:
			return "floating point exception"
		}
	}
	return fmt.Sprint(sig)
}

// RecoverPanic writes a crash dump for a panic on the calling goroutine and
// re-panics so the runtime still prints the traceback.
func RecoverPanic() {
	r := recover()
	if r == nil {
		return
	}
	if path, err := writeCrash(fmt.Sprintf("panic: %v", r)); err == nil {
		fmt.Fprintf(out, "lintel: 崩溃日志已写入 %s\n", path)
	}
	panic(r)
}

// writeCrash dumps the history and all goroutine stacks to crashPath.
func writeCrash(reason string) (string, error) {
	path := crashPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(f, "lintel crash at %s: %s\n\n--- recent log ---\n",
		time.Now().Format(time.RFC3339), reason)
	for _, line := range recentHistory() {
		fmt.Fprintln(f, line)
	}
	fmt.Fprint(f, "\n--- goroutines ---\n")
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	if _, err := f.Write(buf[:n]); err != nil {
		_ = f.Close()
		return "", err
	}
	return path, f.Close()
}

// recentHistory copies the history, but never blocks the crash path forever:
// the faulting goroutine may itself hold the log lock.
func recentHistory() []string {
	done := make(chan []string, 1)
	go func() {
		mu.Lock()
		defer mu.Unlock()
		done <- append([]string(nil), history...)
	}()
	select {
	case lines := <-done:
		return lines
	case <-time.After(crashTimeout):
		return nil
	}
}

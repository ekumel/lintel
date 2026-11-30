package logx

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want Level
		ok   bool
	}{
		{"debug", LevelDebug, true},
		{" INFO ", LevelInfo, true},
		{"warn", LevelWarn, true},
		{"warning", LevelWarn, true},
		{"error", LevelError, true},
		{"", LevelWarn, false},
		{"verbose", LevelWarn, false},
	}
	for _, tc := range cases {
		got, ok := parseLevel(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseLevel(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestHistoryKeepsLatestLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lintel.log")
	f, err := openFile(path)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer f.Close()
	installTestSink(t, f, LevelWarn)

	Warnf("one")
	Debugf("two")
	for i := 0; i < historySize+10; i++ {
		Debugf("line %d", i)
	}

	lines := recentHistory()
	if len(lines) != historySize {
		t.Fatalf("history has %d lines, want %d", len(lines), historySize)
	}
	if last := lines[len(lines)-1]; !strings.Contains(last, "line 265") {
		t.Errorf("last history line = %q, want the newest debug line", last)
	}
	if strings.Contains(strings.Join(lines, "\n"), "one") {
		t.Error("history kept a line older than its bound")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	logged := string(data)
	if !strings.Contains(logged, "WARN one") {
		t.Errorf("log file misses the warn line: %q", logged)
	}
	if strings.Contains(logged, "DEBUG") {
		t.Errorf("log file wrote a filtered debug line: %q", logged)
	}
}

// installTestSink points the logger at a temporary file and level.
func installTestSink(t *testing.T, f *os.File, lvl Level) {
	t.Helper()
	mu.Lock()
	level = lvl
	out = f
	history = nil
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		level = LevelWarn
		out = os.Stderr
		history = nil
		mu.Unlock()
	})
}

func TestWriteCrashDumpsHistory(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "lintel.log")
	t.Setenv("LINTEL_LOG_FILE", logPath)
	f, err := openFile(logPath)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer f.Close()
	installTestSink(t, f, LevelWarn)
	Warnf("boom")

	path, err := writeCrash("segmentation fault")
	if err != nil {
		t.Fatalf("writeCrash: %v", err)
	}
	if !strings.HasPrefix(path, logPath+".crash-") {
		t.Errorf("crash path = %q, want next to %q", path, logPath)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read crash: %v", err)
	}
	if !strings.Contains(string(data), "WARN boom") {
		t.Errorf("crash file misses the last log line: %q", string(data))
	}
	if !strings.Contains(string(data), "--- goroutines ---") {
		t.Errorf("crash file misses the goroutine dump")
	}
}

func TestInitReadsEnvironment(t *testing.T) {
	t.Setenv("LINTEL_LOG_LEVEL", "debug")
	path := filepath.Join(t.TempDir(), "out.log")
	t.Setenv("LINTEL_LOG_FILE", path)
	oldStderr, err := syscall.Dup(2)
	if err != nil {
		t.Fatalf("dup stderr: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Dup2(oldStderr, 2)
		_ = syscall.Close(oldStderr)
	})

	mu.Lock()
	inited = false
	file = nil
	out = os.Stderr
	history = nil
	level = LevelWarn
	mu.Unlock()
	t.Cleanup(func() {
		Close()
		mu.Lock()
		inited = false
		level = LevelWarn
		out = os.Stderr
		history = nil
		mu.Unlock()
	})

	Init()
	mu.Lock()
	got := level
	sink := out
	mu.Unlock()
	if got != LevelDebug {
		t.Errorf("level = %v after LINTEL_LOG_LEVEL=debug, want debug", got)
	}
	if sink == nil || sink.Name() != path {
		t.Errorf("sink = %v, want %q", sink, path)
	}
}

func TestRecoverPanicWritesCrash(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "lintel.log")
	t.Setenv("LINTEL_LOG_FILE", logPath)
	f, err := openFile(logPath)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer f.Close()
	installTestSink(t, f, LevelWarn)
	Warnf("before panic")

	func() {
		defer func() { _ = recover() }()
		func() {
			defer RecoverPanic()
			panic("boom")
		}()
	}()

	matches, err := filepath.Glob(logPath + ".crash-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("crash files = %v (err %v), want exactly one", matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read crash: %v", err)
	}
	if !strings.Contains(string(data), "panic: boom") {
		t.Errorf("crash file misses the panic reason: %q", string(data))
	}
}

package matugen

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sample = `{
  "colors": {
    "source_color": {
      "dark":   {"color": "#6a4eaa"},
      "default":{"color": "#6A4EAA"},
      "light":  {"color": "#6a4eaa"}
    },
    "primary": {"default": {"color": "#d1bcfe"}}
  },
  "mode": "dark"
}`

func TestParse(t *testing.T) {
	got, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if got != "#6a4eaa" {
		t.Fatalf("got %q", got)
	}
}

func TestParseFallsBackToPrimary(t *testing.T) {
	got, err := Parse([]byte(`{"colors":{"primary":{"dark":{"color":"#112233"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "#112233" {
		t.Fatalf("got %q", got)
	}
}

func TestParseRejectsBadOutput(t *testing.T) {
	cases := []string{
		`not json`,
		`{}`,
		`{"colors":{}}`,
		`{"colors":{"primary":{"default":{"color":"purple"}}}}`,
	}
	for _, c := range cases {
		if _, err := Parse([]byte(c)); err == nil {
			t.Errorf("Parse(%q) error = nil", c)
		}
	}
}

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "matugen")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSeedWithRunsTool(t *testing.T) {
	bin := script(t, "cat <<'EOF'\n"+sample+"\nEOF")
	got, err := SeedWith(context.Background(), bin, "/tmp/wall.jpg", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "#6a4eaa" {
		t.Fatalf("got %q", got)
	}
}

func TestSeedWithReportsExit(t *testing.T) {
	bin := script(t, "echo 'boom' >&2; exit 3")
	if _, err := SeedWith(context.Background(), bin, "/tmp/wall.jpg", ""); err == nil {
		t.Fatal("error = nil")
	}
}

func TestSeedWithHonoursContext(t *testing.T) {
	bin := script(t, "sleep 5")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := SeedWith(ctx, bin, "/tmp/wall.jpg", ""); err == nil {
		t.Fatal("error = nil")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("timeout took %v", elapsed)
	}
}

func TestSeedWithPassesScheme(t *testing.T) {
	bin := script(t, `case "$*" in *"--type scheme-expressive"*) cat <<'EOF'
`+sample+`
EOF
	;; *) exit 9;; esac`)
	got, err := SeedWith(context.Background(), bin, "/tmp/wall.jpg", "expressive")
	if err != nil {
		t.Fatal(err)
	}
	if got != "#6a4eaa" {
		t.Fatalf("got %q", got)
	}
}

func TestMissingBinary(t *testing.T) {
	if _, err := SeedWith(context.Background(), "/nonexistent/matugen", "/tmp/x", ""); err != ErrNotFound {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestAvailable(t *testing.T) {
	// Available only reads PATH; it must not panic either way.
	_ = Available()
}

func TestApplyColorWithRunsTemplates(t *testing.T) {
	bin := script(t, `case "$*" in
	*"--dry-run"*) echo "must not be a dry run" >&2; exit 8;;
	*"color hex #aabbcc"*"--type scheme-expressive"*"--mode dark"*) exit 0;;
	*) echo "bad args: $*" >&2; exit 9;;
	esac`)
	if err := ApplyColorWith(context.Background(), bin, "#aabbcc", "expressive", true); err != nil {
		t.Fatal(err)
	}
}

func TestApplyColorWithReportsExit(t *testing.T) {
	bin := script(t, "echo 'boom' >&2; exit 3")
	if err := ApplyColorWith(context.Background(), bin, "#aabbcc", "", false); err == nil {
		t.Fatal("error = nil")
	}
}

func TestApplyColorMissingBinary(t *testing.T) {
	if err := ApplyColorWith(context.Background(), "/nonexistent/matugen", "#aabbcc", "", false); err != ErrNotFound {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestApplyColorWithHonoursContext(t *testing.T) {
	bin := script(t, "sleep 5")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := ApplyColorWith(ctx, bin, "#aabbcc", "", false); err == nil {
		t.Fatal("error = nil")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("timeout took %v", elapsed)
	}
}

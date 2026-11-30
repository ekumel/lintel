// Package matugen runs the optional matugen tool: it reads a seed color from
// its JSON output and can render the user's own matugen templates. It never
// reads or writes matugen configuration files.
package matugen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Command is the executable looked up in PATH.
const Command = "matugen"

// Timeout bounds one extraction; callers may pass a shorter context.
const Timeout = 8 * time.Second

// TemplateTimeout bounds one template run. Rendering several user templates
// can take longer than reading JSON, so it gets its own, larger budget.
const TemplateTimeout = 20 * time.Second

// ErrNotFound reports that matugen is not installed.
var ErrNotFound = errors.New("matugen: not found")

// Available reports whether matugen is in PATH.
func Available() bool {
	_, err := exec.LookPath(Command)
	return err == nil
}

// Seed extracts the source color matugen measured from the image at path,
// using the given scheme (for example "tonal-spot") only as a sanity check.
// lintel regenerates every role from the source colour itself, so the source
// is the only value it needs. It returns a lowercase #rrggbb color.
func Seed(ctx context.Context, path, scheme string) (string, error) {
	return SeedWith(ctx, Command, path, scheme)
}

// SeedWith is Seed with an explicit executable, for tests.
func SeedWith(ctx context.Context, binary, path, scheme string) (string, error) {
	if _, err := exec.LookPath(binary); err != nil {
		return "", ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	args := []string{"image", path, "-j", "hex", "--dry-run", "--prefer", "saturation"}
	if scheme != "" {
		args = append(args, "--type", "scheme-"+scheme)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 500 * time.Millisecond
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("matugen: timed out: %w", ctx.Err())
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return "", fmt.Errorf("matugen: run: %w", err)
		}
		return "", fmt.Errorf("matugen: run: %w: %s", err, msg)
	}
	return Parse(stdout.Bytes())
}

// ApplyColor runs the user's matugen templates with hex as the source color.
// Unlike Seed it does not pass --dry-run, so matugen renders every template
// configured under ~/.config/matugen. lintel never writes that configuration.
func ApplyColor(ctx context.Context, hex, scheme string, dark bool) error {
	return ApplyColorWith(ctx, Command, hex, scheme, dark)
}

// ApplyColorWith is ApplyColor with an explicit executable, for tests.
func ApplyColorWith(ctx context.Context, binary, hex, scheme string, dark bool) error {
	if _, err := exec.LookPath(binary); err != nil {
		return ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, TemplateTimeout)
	defer cancel()

	args := []string{"color", "hex", hex, "--prefer", "saturation", "--quiet"}
	if scheme != "" {
		args = append(args, "--type", "scheme-"+scheme)
	}
	mode := "dark"
	if !dark {
		mode = "light"
	}
	args = append(args, "--mode", mode)

	cmd := exec.CommandContext(ctx, binary, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 500 * time.Millisecond
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("matugen: templates timed out: %w", ctx.Err())
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return fmt.Errorf("matugen: templates: %w", err)
		}
		return fmt.Errorf("matugen: templates: %w: %s", err, msg)
	}
	return nil
}

type output struct {
	Colors map[string]map[string]struct {
		Color string `json:"color"`
	} `json:"colors"`
}

// Parse reads the source color from the JSON matugen printed. The three
// variants (default, dark, light) carry the same color; default wins. Older
// matugen versions may omit source_color, so primary is the fallback.
func Parse(data []byte) (string, error) {
	var out output
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("matugen: parse: %w", err)
	}
	for _, name := range []string{"source_color", "primary"} {
		role, ok := out.Colors[name]
		if !ok {
			continue
		}
		for _, variant := range []string{"default", "dark", "light"} {
			if c, ok := role[variant]; ok && valid(c.Color) {
				return strings.ToLower(c.Color), nil
			}
		}
	}
	return "", errors.New("matugen: no valid source color")
}

func valid(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// Package osd watches the values the on-screen display shows: the default
// sink volume, the backlight, the active input method, and (through niri in
// the app) the focused workspace. Watchers poll at a rate that is cheap
// enough to run only while the OSD is enabled, and they suppress the first
// sample so starting the shell does not flash a display.
package osd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ekumel/lintel/internal/mpris"
	"github.com/ekumel/lintel/internal/system"
)

// Kind is one kind of value the display can show.
type Kind int

const (
	KindVolume Kind = iota
	KindBrightness
	KindInputMethod
	KindWorkspace
)

// Event is one value change. Value carries a percentage for volume and
// brightness and the workspace index for a workspace change; Label carries
// the input method name.
type Event struct {
	Kind  Kind
	Value int
	Label string
	Muted bool
}

const commandTimeout = 2 * time.Second

// WatchVolume polls the default sink every interval and emits when the
// volume or mute state changes.
func WatchVolume(ctx context.Context, interval time.Duration, emit func(Event)) {
	watch(ctx, interval, readVolume, emit)
}

// WatchBrightness polls the first backlight device every interval and emits
// when the percentage changes. Machines without a backlight never emit.
func WatchBrightness(ctx context.Context, interval time.Duration, emit func(Event)) {
	watch(ctx, interval, readBrightness, emit)
}

func watch(ctx context.Context, interval time.Duration, read func() (Event, bool), emit func(Event)) {
	if interval <= 0 {
		interval = 300 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	first := true
	var last Event
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ev, ok := read()
			if !ok {
				continue
			}
			if first {
				first = false
				last = ev
				continue
			}
			if ev != last {
				last = ev
				emit(ev)
			}
		}
	}
}

func readVolume() (Event, bool) {
	out, err := command("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
	if err != nil {
		return Event{}, false
	}
	ev, ok := ParseVolume(out)
	return ev, ok
}

// ParseVolume turns the output of `wpctl get-volume` into an event.
func ParseVolume(out string) (Event, bool) {
	a := system.ParseAudio(out)
	if !a.Known {
		return Event{}, false
	}
	return Event{Kind: KindVolume, Value: a.Volume, Muted: a.Muted}, true
}

func readBrightness() (Event, bool) {
	dirs, err := filepath.Glob("/sys/class/backlight/*")
	if err != nil || len(dirs) == 0 {
		return Event{}, false
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		raw, err := os.ReadFile(filepath.Join(dir, "brightness"))
		if err != nil {
			continue
		}
		max, err := os.ReadFile(filepath.Join(dir, "max_brightness"))
		if err != nil {
			continue
		}
		if percent, ok := ParseBacklight(string(raw), string(max)); ok {
			return Event{Kind: KindBrightness, Value: percent}, true
		}
	}
	return Event{}, false
}

// ParseBacklight converts a raw backlight value and its maximum into a
// percentage.
func ParseBacklight(raw, max string) (int, bool) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, false
	}
	maximum, err := strconv.Atoi(strings.TrimSpace(max))
	if err != nil || maximum <= 0 || value < 0 {
		return 0, false
	}
	percent := int(float64(value)*100/float64(maximum) + 0.5)
	if percent > 100 {
		percent = 100
	}
	return percent, true
}

// WatchInputMethod polls fcitx5 over D-Bus. A failed connection or call
// backs off for thirty seconds, so a session without fcitx stays quiet.
func WatchInputMethod(ctx context.Context, interval time.Duration, emit func(Event)) {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	var bus *mpris.Bus
	defer func() {
		if bus != nil {
			_ = bus.Close()
		}
	}()
	first := true
	last := ""
	for {
		if ctx.Err() != nil {
			return
		}
		if bus == nil {
			dialCtx, cancel := context.WithTimeout(ctx, commandTimeout)
			b, err := mpris.Dial(dialCtx)
			cancel()
			if err != nil {
				if !sleep(ctx, 30*time.Second) {
					return
				}
				continue
			}
			bus = b
		}
		callCtx, cancel := context.WithTimeout(ctx, commandTimeout)
		body, err := bus.Call(callCtx, "org.fcitx.Fcitx5", "/controller",
			"org.fcitx.Fcitx.Controller1", "CurrentInputMethodInfo", "")
		cancel()
		if err != nil {
			_ = bus.Close()
			bus = nil
			if !sleep(ctx, 30*time.Second) {
				return
			}
			continue
		}
		if label, ok := ParseInputMethod(body); ok {
			if first {
				first = false
				last = label
			} else if label != last {
				last = label
				emit(Event{Kind: KindInputMethod, Label: label})
			}
		}
		if !sleep(ctx, interval) {
			return
		}
	}
}

// ParseInputMethod reads the display name from the CurrentInputMethodInfo
// reply. The reply starts with the id and then the human name.
func ParseInputMethod(body []any) (string, bool) {
	if len(body) < 2 {
		return "", false
	}
	id, _ := body[0].(string)
	label, _ := body[1].(string)
	if label == "" {
		label = id
	}
	if label == "" {
		return "", false
	}
	return label, true
}

// sleep waits for d, reporting false when the context ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func command(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

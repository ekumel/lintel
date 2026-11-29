// Package system probes the small set of desktop values the control centre
// shows. Every probe is optional: a missing tool or device yields a
// Known=false value instead of an error.
package system

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Audio is the state of the default sink and source.
type Audio struct {
	Known        bool
	Volume       int
	Muted        bool
	SinkName     string
	SourceKnown  bool
	SourceVolume int
	SourceMuted  bool
	SourceName   string
}

// Brightness is the display backlight, when one exists.
type Brightness struct {
	Known   bool
	Percent int
}

// Wifi is the NetworkManager Wi-Fi state.
type Wifi struct {
	Known     bool
	Enabled   bool
	Connected bool
	SSID      string
}

// Bluetooth is the BlueZ adapter state.
type Bluetooth struct {
	Known   bool
	Powered bool
	Blocked bool
	Name    string
}

// Battery is the first battery, when the machine has one.
type Battery struct {
	Present  bool
	Charging bool
	Percent  int
}

// Snapshot is the control centre's data.
type Snapshot struct {
	Audio      Audio
	Brightness Brightness
	Wifi       Wifi
	Bluetooth  Bluetooth
	Battery    Battery
	Memory     string
	MemPercent int
	Load       string
	Uptime     time.Duration
	Err        string
}

// System owns a cached snapshot and refreshes it in the background.
type System struct {
	mu       sync.RWMutex
	snap     Snapshot
	onChange func()
}

// New returns an unstarted system probe.
func New() *System {
	return &System{}
}

// OnChange registers a callback run after every refresh.
func (s *System) OnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// Snapshot copies the current values.
func (s *System) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snap
}

// Start refreshes immediately, then every four seconds.
func (s *System) Start(ctx context.Context) {
	go func() {
		s.Refresh()
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.Refresh()
			}
		}
	}()
}

// Refresh probes everything and publishes one new snapshot.
func (s *System) Refresh() {
	var out Snapshot
	out.Audio = probeAudio()
	out.Brightness = probeBrightness()
	out.Wifi = probeWifi()
	out.Bluetooth = probeBluetooth()
	out.Battery = probeBattery()
	out.Memory, out.MemPercent = probeMemory()
	out.Load = probeLoad()
	out.Uptime = probeUptime()

	s.mu.Lock()
	s.snap = out
	notify := s.onChange
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func command(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func probeAudio() Audio {
	out, err := command("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
	if err != nil {
		return Audio{}
	}
	a := parseAudio(out)
	a.SinkName = probeAudioName("@DEFAULT_AUDIO_SINK@")
	if src, err := command("wpctl", "get-volume", "@DEFAULT_AUDIO_SOURCE@"); err == nil {
		s := parseAudio(src)
		a.SourceKnown = s.Known
		a.SourceVolume = s.Volume
		a.SourceMuted = s.Muted
		a.SourceName = probeAudioName("@DEFAULT_AUDIO_SOURCE@")
	}
	return a
}

// probeAudioName reads the human description of a PipeWire node. The ID
// changes with the device, so it is resolved through wpctl's default target.
func probeAudioName(target string) string {
	out, err := command("wpctl", "inspect", target)
	if err != nil {
		return ""
	}
	return parseAudioName(out)
}

func parseAudioName(out string) string {
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "node.description", "node.nick":
			name := strings.Trim(strings.TrimSpace(value), `"`)
			if name != "" {
				return name
			}
		}
	}
	return ""
}

func probeUptime() time.Duration {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	sec, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

// ParseAudio turns the output of `wpctl get-volume` into an Audio value.
// The on-screen display uses the same parser as the control centre.
func ParseAudio(out string) Audio { return parseAudio(out) }

func parseAudio(out string) Audio {
	a := Audio{Known: true}
	fields := strings.Fields(out)
	for _, f := range fields {
		if strings.HasPrefix(f, "[") {
			if strings.Contains(f, "MUTED") {
				a.Muted = true
			}
			continue
		}
	}
	if len(fields) >= 2 {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(fields[1], ","), 64); err == nil {
			a.Volume = int(v*100 + 0.5)
		}
	}
	if a.Volume < 0 {
		a.Volume = 0
	}
	if a.Volume > 100 {
		a.Volume = 100
	}
	return a
}

func probeBrightness() Brightness {
	out, err := command("brightnessctl", "-m")
	if err != nil {
		return Brightness{}
	}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.Split(strings.TrimSpace(line), ",")
		if len(parts) < 4 {
			continue
		}
		class := strings.ToLower(parts[1])
		if class != "backlight" {
			continue
		}
		p := strings.TrimSuffix(parts[3], "%")
		if v, err := strconv.Atoi(p); err == nil {
			return Brightness{Known: true, Percent: v}
		}
	}
	return Brightness{}
}

func probeWifi() Wifi {
	out, err := command("nmcli", "-t", "-f", "WIFI,STATE", "general")
	if err != nil {
		return Wifi{}
	}
	w := parseWifi(out)
	if !w.Connected {
		return w
	}
	if rows, err := command("nmcli", "-t", "-f", "ACTIVE,SSID", "dev", "wifi"); err == nil {
		w.SSID = parseWifiSSID(rows)
	}
	return w
}

func parseWifi(out string) Wifi {
	w := Wifi{Known: true}
	parts := strings.SplitN(strings.TrimSpace(out), ":", 2)
	if len(parts) == 2 {
		w.Enabled = parts[0] == "enabled"
		w.Connected = parts[1] == "connected"
	}
	return w
}

func parseWifiSSID(rows string) string {
	for _, line := range strings.Split(rows, "\n") {
		active, ssid, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if active == "yes" || active == "是" {
			return strings.ReplaceAll(ssid, `\:`, ":")
		}
	}
	return ""
}

func probeBluetooth() Bluetooth {
	out, err := command("bluetoothctl", "show")
	if err != nil {
		return Bluetooth{}
	}
	b := parseBluetooth(out)
	if rf, err := command("rfkill", "list", "bluetooth"); err == nil {
		for _, line := range strings.Split(rf, "\n") {
			if strings.Contains(line, "blocked: yes") {
				b.Blocked = true
			}
		}
	}
	return b
}

func parseBluetooth(out string) Bluetooth {
	b := Bluetooth{Known: true}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Powered":
			b.Powered = strings.TrimSpace(value) == "yes"
		case "Name", "Alias":
			if b.Name == "" {
				b.Name = strings.TrimSpace(value)
			}
		}
	}
	return b
}

func probeBattery() Battery {
	paths, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	for _, dir := range paths {
		capRaw, err := os.ReadFile(filepath.Join(dir, "capacity"))
		if err != nil {
			continue
		}
		percent, err := strconv.Atoi(strings.TrimSpace(string(capRaw)))
		if err != nil {
			continue
		}
		status := ""
		if raw, err := os.ReadFile(filepath.Join(dir, "status")); err == nil {
			status = strings.TrimSpace(string(raw))
		}
		return Battery{
			Present:  true,
			Charging: status == "Charging" || status == "Full",
			Percent:  percent,
		}
	}
	return Battery{}
}

func probeMemory() (string, int) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return "", 0
	}
	return parseMeminfo(string(raw))
}

func parseMeminfo(raw string) (string, int) {
	var total, available float64
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(fields[1], 64)
		switch fields[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			available = v
		}
	}
	if total <= 0 {
		return "", 0
	}
	used := total - available
	return fmt.Sprintf("%.1f / %.0f GiB", used/1024/1024, total/1024/1024), int(used/total*100 + 0.5)
}

func probeLoad() string {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 3 {
		return ""
	}
	return strings.Join(fields[:3], " ")
}

// SetVolume sets the default sink volume, unmuting it.
func (s *System) SetVolume(percent int) {
	percent = min(max(percent, 0), 100)
	_, _ = command("wpctl", "set-volume", "@DEFAULT_AUDIO_SINK@", strconv.Itoa(percent)+"%")
	_, _ = command("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "0")
	s.Refresh()
}

// ToggleMute toggles the default sink mute.
func (s *System) ToggleMute() {
	_, _ = command("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "toggle")
	s.Refresh()
}

// SetSourceVolume sets the default source volume, unmuting it.
func (s *System) SetSourceVolume(percent int) {
	percent = min(max(percent, 0), 100)
	_, _ = command("wpctl", "set-volume", "@DEFAULT_AUDIO_SOURCE@", strconv.Itoa(percent)+"%")
	_, _ = command("wpctl", "set-mute", "@DEFAULT_AUDIO_SOURCE@", "0")
	s.Refresh()
}

// ToggleSourceMute toggles the default source mute.
func (s *System) ToggleSourceMute() {
	_, _ = command("wpctl", "set-mute", "@DEFAULT_AUDIO_SOURCE@", "toggle")
	s.Refresh()
}

// SetBrightness sets the display backlight when one is present.
func (s *System) SetBrightness(percent int) {
	percent = min(max(percent, 0), 100)
	_, _ = command("brightnessctl", "set", strconv.Itoa(percent)+"%")
	s.Refresh()
}

// ToggleWifi flips the NetworkManager radio.
func (s *System) ToggleWifi() {
	snap := s.Snapshot()
	if !snap.Wifi.Known {
		return
	}
	state := "on"
	if snap.Wifi.Enabled {
		state = "off"
	}
	_, _ = command("nmcli", "radio", "wifi", state)
	time.Sleep(300 * time.Millisecond)
	s.Refresh()
}

// ToggleBluetooth flips the BlueZ adapter power.
func (s *System) ToggleBluetooth() {
	snap := s.Snapshot()
	if !snap.Bluetooth.Known {
		return
	}
	state := "on"
	if snap.Bluetooth.Powered {
		state = "off"
	}
	if _, err := command("bluetoothctl", "power", state); err != nil {
		_, _ = command("bluetoothctl", "power", state)
	}
	time.Sleep(300 * time.Millisecond)
	s.Refresh()
}

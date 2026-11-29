package system

import "testing"

func TestParseAudio(t *testing.T) {
	got := parseAudio("Volume: 0.42 [MUTED]")
	if !got.Known || got.Volume != 42 || !got.Muted {
		t.Errorf("parseAudio = %+v", got)
	}

	got = parseAudio("Volume: 1.00")
	if got.Volume != 100 || got.Muted {
		t.Errorf("parseAudio full = %+v", got)
	}
}

func TestParseWifi(t *testing.T) {
	got := parseWifi("enabled:connected")
	if !got.Known || !got.Enabled || !got.Connected {
		t.Errorf("parseWifi = %+v", got)
	}
	got = parseWifi("enabled:disconnected")
	if got.Connected {
		t.Errorf("parseWifi disconnected = %+v", got)
	}
}

func TestParseWifiSSID(t *testing.T) {
	if got := parseWifiSSID("no:other\nyes:ZTE\\:tHACDC\n"); got != "ZTE:tHACDC" {
		t.Errorf("parseWifiSSID escaped = %q", got)
	}
	if got := parseWifiSSID("否:其他\n是:家庭\n"); got != "家庭" {
		t.Errorf("parseWifiSSID Chinese = %q", got)
	}
	if got := parseWifiSSID("no:other\n"); got != "" {
		t.Errorf("parseWifiSSID none = %q", got)
	}
}

func TestParseBluetooth(t *testing.T) {
	got := parseBluetooth("Controller 00:11\n\tName: hci0\n\tPowered: yes\n")
	if !got.Known || !got.Powered || got.Name != "hci0" {
		t.Errorf("parseBluetooth = %+v", got)
	}
	got = parseBluetooth("Controller 00:11\n\tPowered: no\n")
	if got.Powered {
		t.Errorf("parseBluetooth off = %+v", got)
	}
}

func TestParseMeminfo(t *testing.T) {
	text := "MemTotal:       32768000 kB\nMemFree: 1000 kB\nMemAvailable:   26214400 kB\n"
	label, percent := parseMeminfo(text)
	if label != "6.2 / 31 GiB" {
		t.Errorf("label = %q", label)
	}
	if percent != 20 {
		t.Errorf("percent = %d, want 20", percent)
	}
	if label, percent := parseMeminfo(""); label != "" || percent != 0 {
		t.Errorf("empty meminfo = %q, %d", label, percent)
	}
}

func TestParseAudioName(t *testing.T) {
	text := "id 42, type PipeWire:Interface:Node\n  node.description = \"Built-in Audio Analog Stereo\"\n  node.name = \"alsa_output\"\n"
	if got := parseAudioName(text); got != "Built-in Audio Analog Stereo" {
		t.Errorf("parseAudioName = %q", got)
	}
	if got := parseAudioName("node.nick = \"Speakers\"\n"); got != "Speakers" {
		t.Errorf("parseAudioName nick = %q", got)
	}
	if got := parseAudioName("nothing here\n"); got != "" {
		t.Errorf("parseAudioName empty = %q", got)
	}
}

package player

import (
	"testing"
	"time"
)

func TestStateFromProps(t *testing.T) {
	props := map[string]any{
		"PlaybackStatus": "Playing",
		"Position":       int64(61_000_000),
		"Metadata": map[string]any{
			"xesam:title":  "Song",
			"xesam:artist": []any{"A", "B"},
			"xesam:album":  "Album",
			"mpris:artUrl": "file:///tmp/cover.png",
			"mpris:length": int64(185_000_000),
		},
	}
	state := stateFromProps("org.mpris.MediaPlayer2.firefox", props)
	if !state.Available || state.Status != "Playing" || !state.Playing() {
		t.Fatalf("state: %#v", state)
	}
	if state.Title != "Song" || state.Artist != "A、B" || state.Album != "Album" {
		t.Fatalf("metadata: %#v", state)
	}
	if state.ArtURL != "file:///tmp/cover.png" {
		t.Fatalf("art: %q", state.ArtURL)
	}
	if state.PlayerName != "firefox" {
		t.Fatalf("player name: %q", state.PlayerName)
	}
	if state.Position != 61*time.Second || state.Length != 185*time.Second {
		t.Fatalf("durations: %v %v", state.Position, state.Length)
	}
	if !state.HasTrack() {
		t.Fatal("track not found")
	}
}

func TestStateFromEmptyProps(t *testing.T) {
	state := stateFromProps("org.mpris.MediaPlayer2.mpd", map[string]any{})
	if !state.Available || state.HasTrack() || state.Status != "" {
		t.Fatalf("state: %#v", state)
	}
}

func TestMetaArtists(t *testing.T) {
	if got := metaArtists("One"); got != "One" {
		t.Fatalf("string artist: %q", got)
	}
	if got := metaArtists([]any{"A", "", "C"}); got != "A、C" {
		t.Fatalf("list artist: %q", got)
	}
	if got := metaArtists(nil); got != "" {
		t.Fatalf("empty artist: %q", got)
	}
}

func TestMicroseconds(t *testing.T) {
	if got := microseconds(int64(1_500_000)); got != 1500*time.Millisecond {
		t.Fatalf("int64: %v", got)
	}
	if got := microseconds(uint64(2_000_000)); got != 2*time.Second {
		t.Fatalf("uint64: %v", got)
	}
	if got := microseconds("nope"); got != 0 {
		t.Fatalf("string: %v", got)
	}
	if got := microseconds(int64(-5)); got != 0 {
		t.Fatalf("negative: %v", got)
	}
}

func TestPlayersList(t *testing.T) {
	names := []string{
		"org.freedesktop.DBus",
		"org.mpris.MediaPlayer2.playerctld",
		"org.mpris.MediaPlayer2.firefox",
		"org.mpris.MediaPlayer2.mpd",
		"org.gnome.Shell",
	}
	got := players(names)
	want := []string{"org.mpris.MediaPlayer2.firefox", "org.mpris.MediaPlayer2.mpd"}
	if len(got) != len(want) {
		t.Fatalf("players: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("players: %v", got)
		}
	}
}

func TestChoose(t *testing.T) {
	track := func(status string, playing bool) State {
		state := State{Available: true, Status: status, Title: "Song"}
		return state
	}
	reads := []read{
		{name: "org.mpris.MediaPlayer2.firefox", state: track("Paused", false)},
		{name: "org.mpris.MediaPlayer2.mpd", state: track("Playing", true)},
	}
	if got := choose("", reads); got.name != "org.mpris.MediaPlayer2.mpd" {
		t.Fatalf("playing player not preferred: %v", got.name)
	}
	if got := choose("org.mpris.MediaPlayer2.firefox", reads); got.name != "org.mpris.MediaPlayer2.firefox" {
		t.Fatalf("current player not kept: %v", got.name)
	}
	// The current player without metadata loses to one with a track.
	reads[0].state = State{Available: true, Status: "Stopped"}
	if got := choose("org.mpris.MediaPlayer2.firefox", reads); got.name != "org.mpris.MediaPlayer2.mpd" {
		t.Fatalf("chose %v", got.name)
	}
	if got := choose("", nil); got.name != "" {
		t.Fatalf("chose %q from no players", got.name)
	}
}

func TestFormatPosition(t *testing.T) {
	cases := map[time.Duration]string{
		0:                               "0:00",
		5 * time.Second:                 "0:05",
		65 * time.Second:                "1:05",
		3725 * time.Second:              "1:02:05",
		-3 * time.Second:                "0:00",
		59*time.Minute + 59*time.Second: "59:59",
	}
	for d, want := range cases {
		if got := FormatPosition(d); got != want {
			t.Fatalf("FormatPosition(%v) = %q, want %q", d, got, want)
		}
	}
}

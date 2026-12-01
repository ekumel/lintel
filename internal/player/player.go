// Package player reads and controls MPRIS media players over the session
// bus. It keeps one snapshot of the player worth showing and follows the
// signals the players emit, so the dashboard never polls metadata.
package player

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ekumel/lintel/internal/mpris"
)

const (
	// busPrefix starts every MPRIS player bus name.
	busPrefix = "org.mpris.MediaPlayer2."
	// playerctld mirrors the active player; showing it would duplicate one.
	playerctld = busPrefix + "playerctld"

	// objectPath is where a player keeps its MPRIS interfaces.
	objectPath = "/org/mpris/MediaPlayer2"
	// playerIface is the interface with playback state and transport.
	playerIface = "org.mpris.MediaPlayer2.Player"

	// Timeout bounds every call to the bus.
	Timeout = 2 * time.Second
)

// State is a snapshot of the current media player.
type State struct {
	// Available is true when a player answered.
	Available  bool
	Status     string
	Title      string
	Artist     string
	Album      string
	ArtURL     string
	PlayerName string
	Position   time.Duration
	Length     time.Duration
}

// Playing reports whether the player is playing right now.
func (s State) Playing() bool { return s.Status == "Playing" }

// HasTrack reports whether there is something to show in the media page.
func (s State) HasTrack() bool {
	return s.Available && (s.Title != "" || s.Artist != "" || s.Album != "")
}

// Action is one of the media commands the dashboard sends. The values are
// the MPRIS methods of the player interface.
type Action string

const (
	ActionPrevious  Action = "Previous"
	ActionPlayPause Action = "PlayPause"
	ActionNext      Action = "Next"
)

// Client follows the players on the session bus. Its methods are safe to
// call from any goroutine.
type Client struct {
	bus      *mpris.Bus
	onChange func()

	mu     sync.Mutex
	state  State
	active string
	closed bool

	wake      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// Dial connects to the session bus, subscribes to player signals and reads
// the first snapshot. onChange runs when the snapshot changes, always in the
// client's own goroutine; the dashboard hops to the UI thread from there.
func Dial(ctx context.Context, onChange func()) (*Client, error) {
	bus, err := mpris.Dial(ctx)
	if err != nil {
		return nil, err
	}
	c := &Client{
		bus:      bus,
		onChange: onChange,
		wake:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	rules := []string{
		"type='signal',interface='org.freedesktop.DBus.Properties',member='PropertiesChanged',path='" + objectPath + "'",
		"type='signal',interface='org.freedesktop.DBus',member='NameOwnerChanged'",
		"type='signal',interface='" + playerIface + "',member='Seeked'",
	}
	for _, rule := range rules {
		if err := bus.AddMatch(ctx, rule); err != nil {
			_ = bus.Close()
			return nil, err
		}
	}
	bus.SetSignalHandler(c.signal)
	go c.loop()
	if err := c.Refresh(ctx); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// Close ends the connection and the goroutines behind the client.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		close(c.done)
		err = c.bus.Close()
	})
	return err
}

// State is the last snapshot.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// signal runs in the bus read goroutine, which must never wait on a call of
// its own connection, so it only wakes the worker.
func (c *Client) signal(*mpris.Message) {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Client) loop() {
	for {
		select {
		case <-c.wake:
			ctx, cancel := context.WithTimeout(context.Background(), Timeout)
			_ = c.Refresh(ctx)
			cancel()
		case <-c.done:
			return
		}
	}
}

// Refresh reads every player and keeps the one worth showing. It also
// refreshes the position, which MPRIS does not signal.
func (c *Client) Refresh(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	names, err := c.bus.ListNames(ctx)
	if err != nil {
		return err
	}
	candidates := players(names)
	reads := make([]read, 0, len(candidates))
	for _, name := range candidates {
		props, err := c.bus.GetAll(ctx, name, objectPath, playerIface)
		if err != nil {
			continue
		}
		reads = append(reads, read{name: name, state: stateFromProps(name, props)})
	}

	c.mu.Lock()
	current := c.active
	c.mu.Unlock()
	chosen := choose(current, reads)
	if chosen.name == "" {
		c.set("", State{})
		return nil
	}
	c.set(chosen.name, chosen.state)
	return nil
}

// Control sends one transport command to the player being shown.
func (c *Client) Control(ctx context.Context, action Action) error {
	c.mu.Lock()
	active, available := c.active, c.state.Available
	c.mu.Unlock()
	if !available || active == "" {
		return errors.New("no player to control")
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	_, err := c.bus.Call(ctx, active, objectPath, playerIface, string(action), "")
	return err
}

// set stores a snapshot and tells the owner when it changed.
func (c *Client) set(active string, state State) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	changed := c.active != active || c.state != state
	c.active, c.state = active, state
	onChange := c.onChange
	c.mu.Unlock()
	if changed && onChange != nil {
		onChange()
	}
}

// players returns the MPRIS players among the bus names.
func players(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, busPrefix) || name == playerctld {
			continue
		}
		out = append(out, name)
	}
	return out
}

type read struct {
	name  string
	state State
}

// choose picks the player to show: the one already shown if it still has a
// track, then the playing one, then a paused one, then whatever is left.
func choose(current string, reads []read) read {
	for _, r := range reads {
		if r.name == current && r.state.HasTrack() {
			return r
		}
	}
	for _, r := range reads {
		if r.state.Playing() && r.state.HasTrack() {
			return r
		}
	}
	for _, r := range reads {
		if r.state.HasTrack() {
			return r
		}
	}
	if len(reads) > 0 {
		return reads[0]
	}
	return read{}
}

// stateFromProps turns the MPRIS player properties into a snapshot.
func stateFromProps(name string, props map[string]any) State {
	state := State{
		Available:  true,
		PlayerName: strings.TrimPrefix(name, busPrefix),
	}
	if status, ok := props["PlaybackStatus"].(string); ok {
		state.Status = status
	}
	state.Position = microseconds(props["Position"])
	if meta, ok := props["Metadata"].(map[string]any); ok {
		state.Title = metaString(meta, "xesam:title")
		state.Artist = metaArtists(meta["xesam:artist"])
		state.Album = metaString(meta, "xesam:album")
		state.ArtURL = metaString(meta, "mpris:artUrl")
		state.Length = microseconds(meta["mpris:length"])
	}
	return state
}

// metaString reads a string field of the metadata dictionary.
func metaString(meta map[string]any, key string) string {
	value, _ := meta[key].(string)
	return strings.TrimSpace(value)
}

// metaArtists joins the artist list MPRIS sends.
func metaArtists(value any) string {
	switch artists := value.(type) {
	case string:
		return strings.TrimSpace(artists)
	case []any:
		names := make([]string, 0, len(artists))
		for _, artist := range artists {
			if name, ok := artist.(string); ok && name != "" {
				names = append(names, name)
			}
		}
		return strings.Join(names, "、")
	default:
		return ""
	}
}

// microseconds reads an MPRIS duration, which is a count of microseconds.
func microseconds(value any) time.Duration {
	var n int64
	switch v := value.(type) {
	case int64:
		n = v
	case uint64:
		if v > 1<<62 {
			return 0
		}
		n = int64(v)
	case int32:
		n = int64(v)
	case uint32:
		n = int64(v)
	case float64:
		n = int64(v)
	default:
		return 0
	}
	if n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Microsecond
}

// FormatPosition renders a position or a length as m:ss, or h:mm:ss for
// tracks longer than an hour.
func FormatPosition(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d / time.Second)
	hours := total / 3600
	minutes := total % 3600 / 60
	seconds := total % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

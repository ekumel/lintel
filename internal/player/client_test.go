package player

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ekumel/lintel/internal/mpris"
)

// fakePlayer is a minimal MPRIS player on the session bus. The dashboard's
// media page talks to it through the same paths a real player uses.
type fakePlayer struct {
	bus *mpris.Bus

	mu      sync.Mutex
	status  string
	title   string
	actions []string
}

func newFakePlayer(t *testing.T, name string) *fakePlayer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	bus, err := mpris.Dial(ctx)
	if err != nil {
		t.Skipf("会话总线不可用: %v", err)
	}
	t.Cleanup(func() { _ = bus.Close() })
	_, err = bus.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "RequestName", "su", name, uint32(0))
	if err != nil {
		t.Fatalf("request name: %v", err)
	}
	p := &fakePlayer{bus: bus, status: "Playing", title: "Fake Song"}
	bus.SetMethodHandler(func(m *mpris.Message) (string, []any, error) {
		switch m.Member() {
		case "GetAll":
			return "a{sv}", []any{p.props()}, nil
		case "PlayPause", "Next", "Previous":
			p.mu.Lock()
			p.actions = append(p.actions, m.Member())
			p.mu.Unlock()
			return "", nil, nil
		}
		return "", nil, nil
	})
	return p
}

func (p *fakePlayer) props() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return map[string]any{
		"PlaybackStatus": p.status,
		"Position":       int64(42_000_000),
		"Metadata": map[string]any{
			"xesam:title":  p.title,
			"xesam:artist": []any{"A", "B"},
			"mpris:length": int64(200_000_000),
		},
	}
}

// setStatus changes PlaybackStatus and announces it like a real player.
func (p *fakePlayer) setStatus(status string) {
	p.mu.Lock()
	p.status = status
	p.mu.Unlock()
	err := p.bus.Emit(objectPath, "org.freedesktop.DBus.Properties", "PropertiesChanged",
		"sa{sv}as", "org.mpris.MediaPlayer2.Player",
		map[string]any{"PlaybackStatus": status}, []string{})
	if err != nil {
		panic(err)
	}
}

func (p *fakePlayer) recorded() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.actions...)
}

func TestClientFollowsPlayer(t *testing.T) {
	const name = "org.mpris.MediaPlayer2.linteltest"
	p := newFakePlayer(t, name)

	changed := make(chan struct{}, 8)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := Dial(ctx, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()

	state := client.State()
	if !state.Available || !state.HasTrack() || !state.Playing() {
		t.Fatalf("state: %#v", state)
	}
	if state.Title != "Fake Song" || state.Artist != "A、B" || state.PlayerName != "linteltest" {
		t.Fatalf("state: %#v", state)
	}
	if state.Position != 42*time.Second || state.Length != 200*time.Second {
		t.Fatalf("durations: %v %v", state.Position, state.Length)
	}

	// A pause command reaches the player's method.
	if err := client.Control(ctx, ActionPlayPause); err != nil {
		t.Fatalf("control: %v", err)
	}
	if got := p.recorded(); len(got) != 1 || got[0] != "PlayPause" {
		t.Fatalf("actions: %v", got)
	}

	// PropertiesChanged wakes the client, which reads the player again.
	p.setStatus("Paused")
	deadline := time.Now().Add(3 * time.Second)
	for {
		if s := client.State(); s.Status == "Paused" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("状态未更新: %#v", client.State())
		}
		select {
		case <-changed:
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestClientWithoutPlayers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Dial(ctx, nil)
	if err != nil {
		t.Skipf("会话总线不可用: %v", err)
	}
	defer client.Close()
	if state := client.State(); state.HasTrack() {
		t.Fatalf("found a track: %#v", state)
	}
}

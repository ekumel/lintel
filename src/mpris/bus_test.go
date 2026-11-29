package mpris

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestBusListsNames talks to the session bus this test runs on. It is the
// only test that needs a desktop session, and skips without one.
func TestBusListsNames(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping the session bus test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	bus, err := Dial(ctx)
	if err != nil {
		t.Skipf("no session bus: %v", err)
	}
	defer bus.Close()
	if !strings.HasPrefix(bus.Unique(), ":") {
		t.Fatalf("unique name %q does not start with a colon", bus.Unique())
	}
	names, err := bus.ListNames(ctx)
	if err != nil {
		t.Fatalf("list names: %v", err)
	}
	found := false
	for _, name := range names {
		if name == "org.freedesktop.DBus" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("org.freedesktop.DBus missing from %v", names)
	}
}

// TestBusSubscribe checks that a signal subscription round-trips through
// the bus.
func TestBusSubscribe(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping the session bus test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	bus, err := Dial(ctx)
	if err != nil {
		t.Skipf("no session bus: %v", err)
	}
	defer bus.Close()

	got := make(chan *Message, 4)
	bus.SetSignalHandler(func(m *Message) {
		select {
		case got <- m:
		default:
		}
	})
	rule := "type='signal',interface='org.freedesktop.DBus',member='NameOwnerChanged'"
	if err := bus.AddMatch(ctx, rule); err != nil {
		t.Fatalf("add match: %v", err)
	}
	// Make a name appear, which the daemon announces with a signal.
	_, err = bus.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "RequestName", "su", "org.lintel.Test.Signal", uint32(0))
	if err != nil {
		t.Fatalf("request name: %v", err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case m := <-got:
			if m.Signal() && m.Member() == "NameOwnerChanged" {
				return
			}
			// NameAcquired is unicast to this connection whatever the
			// match rule says, so skip signals the rule did not ask for.
		case <-deadline:
			t.Fatal("no signal arrived")
		}
	}
}

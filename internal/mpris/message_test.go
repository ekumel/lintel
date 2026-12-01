package mpris

import (
	"bytes"
	"reflect"
	"testing"
)

func TestParseSignature(t *testing.T) {
	cases := []string{"s", "as", "a{sv}", "(yv)", "a{sv}i", "oa{sv}"}
	for _, sig := range cases {
		types, err := parseTypes(sig)
		if err != nil {
			t.Fatalf("parse(%q): %v", sig, err)
		}
		if len(types) == 0 {
			t.Fatalf("parse(%q) returned no types", sig)
		}
	}
	if _, err := parseTypes("("); err == nil {
		t.Fatal("parse of an unterminated struct succeeded")
	}
	if _, err := parseTypes("a{"); err == nil {
		t.Fatal("parse of an unterminated dict succeeded")
	}
}

func TestBodyRoundTrip(t *testing.T) {
	cases := []struct {
		sig  string
		body []any
		want []any
	}{
		{sig: "s", body: []any{"hello"}, want: []any{"hello"}},
		{sig: "su", body: []any{"org.example.Player", uint32(7)}, want: []any{"org.example.Player", uint32(7)}},
		{sig: "as", body: []any{[]string{"a", "b"}}, want: []any{[]any{"a", "b"}}},
		{
			sig:  "a{sv}",
			body: []any{map[string]any{"title": "Song", "length": int64(3000000)}},
			want: []any{map[string]any{"title": "Song", "length": int64(3000000)}},
		},
		{
			sig:  "a{sv}x",
			body: []any{map[string]any{"ok": true}, int64(-5)},
			want: []any{map[string]any{"ok": true}, int64(-5)},
		},
		{
			sig:  "aay",
			body: []any{[]any{[]byte{1, 2}, []byte{3}}},
			want: []any{[]any{[]byte{1, 2}, []byte{3}}},
		},
		{
			sig:  "(sv)",
			body: []any{[]any{"name", Variant{Sig: "u", Value: uint32(3)}}},
			want: []any{[]any{"name", uint32(3)}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.sig, func(t *testing.T) {
			body, err := encodeBody(16, tc.sig, tc.body)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			types, err := parseTypes(tc.sig)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			d := &decoder{b: body}
			var got []any
			for _, typ := range types {
				value, err := d.decode(typ)
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				got = append(got, value)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
			if d.off != len(body) {
				t.Fatalf("decoded %d of %d bytes", d.off, len(body))
			}
		})
	}
}

func TestMessageRoundTrip(t *testing.T) {
	m := &Message{
		typ:         methodCall,
		serial:      42,
		destination: "org.mpris.MediaPlayer2.player",
		path:        "/org/mpris/MediaPlayer2",
		iface:       "org.freedesktop.DBus.Properties",
		member:      "GetAll",
		sig:         "s",
		body:        []any{"org.mpris.MediaPlayer2.Player"},
	}
	data, err := marshalMessage(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got, n, err := unmarshalMessage(data)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if n != len(data) {
		t.Fatalf("decoded %d bytes, message is %d", n, len(data))
	}
	if got.serial != 42 || got.path != m.path || got.member != m.member ||
		got.iface != m.iface || got.destination != m.destination {
		t.Fatalf("header mismatch: %#v", got)
	}
	if len(got.body) != 1 || got.body[0] != "org.mpris.MediaPlayer2.Player" {
		t.Fatalf("body mismatch: %#v", got.body)
	}
}

func TestUnmarshalRejectsShort(t *testing.T) {
	if _, _, err := unmarshalMessage([]byte("l\x01")); err == nil {
		t.Fatal("short message decoded")
	}
}

func TestSignalsDecode(t *testing.T) {
	// A PropertiesChanged signal for an MPRIS player, as the bus sends it.
	sig := "sa{sv}as"
	body, err := encodeBody(0, sig, []any{
		"org.mpris.MediaPlayer2.Player",
		map[string]any{"PlaybackStatus": "Playing", "Metadata": map[string]any{"xesam:title": "Song"}},
		[]string{},
	})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	types, _ := parseTypes(sig)
	d := &decoder{b: body}
	values := make([]any, 0, len(types))
	for _, typ := range types {
		v, err := d.decode(typ)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		values = append(values, v)
	}
	if values[0] != "org.mpris.MediaPlayer2.Player" {
		t.Fatalf("interface: %#v", values[0])
	}
	changed, ok := values[1].(map[string]any)
	if !ok {
		t.Fatalf("changed is %T", values[1])
	}
	if changed["PlaybackStatus"] != "Playing" {
		t.Fatalf("status: %#v", changed["PlaybackStatus"])
	}
	meta, ok := changed["Metadata"].(map[string]any)
	if !ok || meta["xesam:title"] != "Song" {
		t.Fatalf("metadata: %#v", changed["Metadata"])
	}
}

func TestAlignUp(t *testing.T) {
	if alignUp(16, 8) != 16 || alignUp(17, 8) != 24 || alignUp(21, 4) != 24 {
		t.Fatal("alignUp is wrong")
	}
}

func TestSplitAddress(t *testing.T) {
	network, target, err := splitAddress("unix:path=/run/user/1000/bus,guid=abc")
	if err != nil {
		t.Fatalf("path address: %v", err)
	}
	if network != "unix" || target != "/run/user/1000/bus" {
		t.Fatalf("path address: %q %q", network, target)
	}
	network, target, err = splitAddress("unix:abstract=/tmp/dbus-X,guid=abc")
	if err != nil {
		t.Fatalf("abstract address: %v", err)
	}
	if network != "unix" || !bytes.HasPrefix([]byte(target), []byte{0}) {
		t.Fatalf("abstract address: %q %q", network, target)
	}
	if _, _, err := splitAddress("tcp:host=localhost"); err == nil {
		t.Fatal("tcp address accepted")
	}
}

// A dictionary with more than one entry is the shape every player's
// GetAll reply has, and each entry starts on an eight-byte boundary.
func TestMultiEntryDictionary(t *testing.T) {
	props := map[string]any{
		"PlaybackStatus": "Playing",
		"Position":       int64(42_000_000),
		"Metadata": map[string]any{
			"xesam:title":  "Fake Song",
			"xesam:artist": []any{"A", "B"},
			"mpris:length": int64(200_000_000),
		},
	}
	m := &Message{typ: methodReturn, serial: 7, replySerial: 3, destination: ":1.5", sig: "a{sv}", body: []any{props}}
	data, err := marshalMessage(m)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := unmarshalMessage(data)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.body) != 1 {
		t.Fatalf("body: %#v", got.body)
	}
	decoded, ok := got.body[0].(map[string]any)
	if !ok {
		t.Fatalf("body type: %T", got.body[0])
	}
	if decoded["PlaybackStatus"] != "Playing" {
		t.Fatalf("props: %#v", decoded)
	}
	meta, ok := decoded["Metadata"].(map[string]any)
	if !ok || meta["xesam:title"] != "Fake Song" {
		t.Fatalf("metadata: %#v", decoded["Metadata"])
	}
	if pos, ok := decoded["Position"].(int64); !ok || pos != 42_000_000 {
		t.Fatalf("position: %#v", decoded["Position"])
	}
}

// Package notify implements the org.freedesktop.Notifications service that
// lintel offers on the session bus, and parses what applications send.
package notify

import (
	"image"
	"time"
)

// Action is one button of a notification.
type Action struct {
	ID    string
	Label string
}

// Notification is one notification after parsing.
type Notification struct {
	ID           uint32
	AppName      string
	AppIcon      string
	Summary      string
	Body         string
	Actions      []Action
	Urgency      int
	Resident     bool
	DesktopEntry string
	Timeout      int
	Created      time.Time
	Read         bool
	Image        image.Image

	imageData any
	imagePath string
}

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asUint32(v any) (uint32, bool) {
	switch n := v.(type) {
	case uint32:
		return n, true
	case int32:
		if n < 0 {
			return 0, false
		}
		return uint32(n), true
	case int:
		if n < 0 {
			return 0, false
		}
		return uint32(n), true
	}
	return 0, false
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int32:
		return int(n), true
	case int:
		return n, true
	case uint32:
		return int(n), true
	case uint8:
		return int(n), true
	}
	return 0, false
}

// parseActions reads the action array, which holds pairs of id and label.
func parseActions(value any) []Action {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]Action, 0, len(items)/2)
	for i := 0; i+1 < len(items); i += 2 {
		id, ok1 := asString(items[i])
		label, ok2 := asString(items[i+1])
		if !ok1 || !ok2 {
			continue
		}
		out = append(out, Action{ID: id, Label: label})
	}
	return out
}

// parseHints reads the hints dictionary. Unknown hints are ignored.
func parseHints(value any) (urgency int, resident bool, desktopEntry, imagePath string, imageData any) {
	urgency = 1
	hints, ok := value.(map[string]any)
	if !ok {
		return
	}
	if v, ok := asInt(hints["urgency"]); ok {
		if v < 0 {
			v = 0
		}
		if v > 2 {
			v = 2
		}
		urgency = v
	}
	resident, _ = hints["resident"].(bool)
	if s, ok := hints["desktop-entry"].(string); ok {
		desktopEntry = s
	}
	if s, ok := hints["image-path"].(string); ok {
		imagePath = s
	}
	imageData = hints["image-data"]
	return
}

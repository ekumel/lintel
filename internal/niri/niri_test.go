package niri

import (
	"encoding/json"
	"testing"
)

func mustEvent(t *testing.T, raw string) event {
	t.Helper()
	var ev event
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return ev
}

func TestWorkspaceLabel(t *testing.T) {
	name := "web"
	if got := (Workspace{Idx: 4}).Label(); got != "4" {
		t.Errorf("unnamed label = %q", got)
	}
	if got := (Workspace{Idx: 4, Name: &name}).Label(); got != "web" {
		t.Errorf("named label = %q", got)
	}
	empty := ""
	if got := (Workspace{Idx: 4, Name: &empty}).Label(); got != "4" {
		t.Errorf("empty name label = %q", got)
	}
}

func TestVisibleWorkspaces(t *testing.T) {
	var ws []Workspace
	for i := 1; i <= 9; i++ {
		ws = append(ws, Workspace{ID: i, Idx: i, IsFocused: i == 7})
	}
	got := (Snapshot{Workspaces: ws}).VisibleWorkspaces(5)
	if len(got) != 5 {
		t.Fatalf("len = %d, want 5", len(got))
	}
	if got[0].Idx != 5 || got[4].Idx != 9 {
		t.Errorf("window = %d..%d, want 5..9", got[0].Idx, got[4].Idx)
	}

	// At the left edge the window clamps to the first workspace.
	for i := range ws {
		ws[i].IsFocused = ws[i].Idx == 1
	}
	got = (Snapshot{Workspaces: ws}).VisibleWorkspaces(5)
	if got[0].Idx != 1 || got[4].Idx != 5 {
		t.Errorf("left clamp = %d..%d, want 1..5", got[0].Idx, got[4].Idx)
	}
}

func TestWorkspacesChangedAndActivation(t *testing.T) {
	c := New()
	c.applyLocked(mustEvent(t, `{"WorkspacesChanged":{"workspaces":[
		{"id":1,"idx":1,"is_active":true,"is_focused":true},
		{"id":2,"idx":2}
	]}}`))
	snap := c.Snapshot()
	if len(snap.Workspaces) != 2 || !snap.Workspaces[0].IsFocused {
		t.Fatalf("snapshot after WorkspacesChanged = %+v", snap.Workspaces)
	}

	c.applyLocked(mustEvent(t, `{"WorkspaceActivated":{"id":2,"focused":true}}`))
	snap = c.Snapshot()
	if snap.Workspaces[0].IsActive || snap.Workspaces[0].IsFocused {
		t.Errorf("old workspace still active/focused: %+v", snap.Workspaces[0])
	}
	if !snap.Workspaces[1].IsActive || !snap.Workspaces[1].IsFocused {
		t.Errorf("new workspace not active/focused: %+v", snap.Workspaces[1])
	}
}

func TestWindowEvents(t *testing.T) {
	c := New()
	c.applyLocked(mustEvent(t, `{"WindowsChanged":{"windows":[
		{"id":10,"title":"kitty","workspace_id":1,"is_focused":true},
		{"id":11,"app_id":"firefox","workspace_id":1}
	]}}`))
	if got := c.Snapshot().WindowCount(1); got != 2 {
		t.Fatalf("WindowCount = %d, want 2", got)
	}

	c.applyLocked(mustEvent(t, `{"WindowFocusChanged":{"id":11}}`))
	snap := c.Snapshot()
	if snap.Windows[0].IsFocused || !snap.Windows[1].IsFocused {
		t.Errorf("focus did not move: %+v", snap.Windows)
	}
	if title := snap.ActiveTitle(); title != "firefox" {
		t.Errorf("ActiveTitle = %q, want firefox", title)
	}

	c.applyLocked(mustEvent(t, `{"WindowFocusChanged":{"id":null}}`))
	if _, ok := c.Snapshot().ActiveWindow(); ok {
		t.Error("ActiveWindow still present after focus cleared")
	}

	c.applyLocked(mustEvent(t, `{"WindowClosed":{"id":11}}`))
	if got := c.Snapshot().WindowCount(1); got != 1 {
		t.Errorf("WindowCount after close = %d, want 1", got)
	}
}

func TestActiveWindowFallsBackToWorkspace(t *testing.T) {
	id := 42
	s := Snapshot{
		Workspaces: []Workspace{{ID: 1, Idx: 1, IsFocused: true, ActiveWindowID: &id}},
		Windows:    []Window{{ID: 42, Title: "steam", WorkspaceID: 1}},
	}
	w, ok := s.ActiveWindow()
	if !ok || w.Title != "steam" {
		t.Fatalf("ActiveWindow = %+v, %v", w, ok)
	}
}

func TestActiveTitleFallbacks(t *testing.T) {
	if got := (Snapshot{}).ActiveTitle(); got != "桌面" {
		t.Errorf("empty ActiveTitle = %q", got)
	}
	if got := (Snapshot{Err: "offline"}).ActiveTitle(); got != "niri 未连接" {
		t.Errorf("offline ActiveTitle = %q", got)
	}
	name := "web"
	if got := (Snapshot{Workspaces: []Workspace{{ID: 1, Idx: 3, Name: &name, IsFocused: true}}}).ActiveTitle(); got != "工作区 web" {
		t.Errorf("workspace ActiveTitle = %q", got)
	}
}

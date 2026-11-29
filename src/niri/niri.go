// Package niri talks to the niri compositor over its JSON IPC. It keeps a
// snapshot of workspaces and windows up to date from the event stream and
// falls back to reconnecting when niri restarts.
package niri

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Workspace mirrors niri's workspace object.
type Workspace struct {
	ID             int     `json:"id"`
	Idx            int     `json:"idx"`
	Name           *string `json:"name"`
	Output         string  `json:"output"`
	IsUrgent       bool    `json:"is_urgent"`
	IsActive       bool    `json:"is_active"`
	IsFocused      bool    `json:"is_focused"`
	ActiveWindowID *int    `json:"active_window_id"`
}

// Label is the workspace's name, or its index.
func (w Workspace) Label() string {
	if w.Name != nil && *w.Name != "" {
		return *w.Name
	}
	return strconv.Itoa(w.Idx)
}

// Window mirrors the fields of niri's window object that lintel uses.
type Window struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	AppID          string `json:"app_id"`
	PID            int    `json:"pid"`
	WorkspaceID    int    `json:"workspace_id"`
	IsFocused      bool   `json:"is_focused"`
	IsFloating     bool   `json:"is_floating"`
	IsUrgent       bool   `json:"is_urgent"`
	FocusTimestamp struct {
		Secs  int64 `json:"secs"`
		Nanos int64 `json:"nanos"`
	} `json:"focus_timestamp"`
}

// Snapshot is an immutable view of niri's state.
type Snapshot struct {
	Workspaces []Workspace
	Windows    []Window
	Connected  bool
	Err        string
}

// Clone copies the slices so views can read without holding the lock.
func (s Snapshot) Clone() Snapshot {
	out := s
	out.Workspaces = append([]Workspace(nil), s.Workspaces...)
	out.Windows = append([]Window(nil), s.Windows...)
	return out
}

// FocusedWorkspace returns the focused workspace, or the first active one.
func (s Snapshot) FocusedWorkspace() (Workspace, bool) {
	for _, w := range s.Workspaces {
		if w.IsFocused {
			return w, true
		}
	}
	for _, w := range s.Workspaces {
		if w.IsActive {
			return w, true
		}
	}
	if len(s.Workspaces) > 0 {
		return s.Workspaces[0], true
	}
	return Workspace{}, false
}

// VisibleWorkspaces returns at most max workspaces, centred on the focused
// one. niri can expose many named empty workspaces; the strip stays compact.
func (s Snapshot) VisibleWorkspaces(max int) []Workspace {
	ws := append([]Workspace(nil), s.Workspaces...)
	sort.Slice(ws, func(i, j int) bool { return ws[i].Idx < ws[j].Idx })
	if max <= 0 || len(ws) <= max {
		return ws
	}
	focus := 0
	for i, w := range ws {
		if w.IsFocused {
			focus = i
			break
		}
	}
	start := focus - max/2
	if start < 0 {
		start = 0
	}
	if start+max > len(ws) {
		start = len(ws) - max
	}
	return ws[start : start+max]
}

// WindowCount counts windows on a workspace.
func (s Snapshot) WindowCount(workspaceID int) int {
	n := 0
	for _, w := range s.Windows {
		if w.WorkspaceID == workspaceID {
			n++
		}
	}
	return n
}

// ActiveWindow returns the focused window, falling back to the focused
// workspace's active window.
func (s Snapshot) ActiveWindow() (Window, bool) {
	for _, w := range s.Windows {
		if w.IsFocused {
			return w, true
		}
	}
	if ws, ok := s.FocusedWorkspace(); ok && ws.ActiveWindowID != nil {
		for _, w := range s.Windows {
			if w.ID == *ws.ActiveWindowID {
				return w, true
			}
		}
	}
	return Window{}, false
}

// ActiveTitle is a human-readable description of the current focus.
func (s Snapshot) ActiveTitle() string {
	if w, ok := s.ActiveWindow(); ok {
		if w.Title != "" {
			return w.Title
		}
		if w.AppID != "" {
			return w.AppID
		}
	}
	if ws, ok := s.FocusedWorkspace(); ok {
		return "工作区 " + ws.Label()
	}
	if s.Err != "" {
		return "niri 未连接"
	}
	return "桌面"
}

// Client keeps the snapshot and sends actions.
type Client struct {
	mu       sync.RWMutex
	snap     Snapshot
	onChange func()

	ctx context.Context
}

// New returns an unstarted client.
func New() *Client {
	return &Client{ctx: context.Background()}
}

// OnChange registers the callback run after every snapshot update.
func (c *Client) OnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

// Snapshot copies the current state under the lock.
func (c *Client) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap.Clone()
}

// Start launches the event-stream reader.
func (c *Client) Start(ctx context.Context) {
	c.ctx = ctx
	go c.loop()
}

func (c *Client) loop() {
	for {
		if c.ctx.Err() != nil {
			return
		}
		err := c.stream()
		if c.ctx.Err() != nil {
			return
		}
		// The event stream can be unavailable even when one-shot IPC works
		// (for example during a compositor reload). Poll a snapshot instead,
		// then try the stream again.
		if refreshErr := c.refresh(); refreshErr != nil {
			c.fail(err)
		}
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// refresh pulls a one-shot snapshot when the event stream is unavailable.
func (c *Client) refresh() error {
	ctx, cancel := context.WithTimeout(c.ctx, 2500*time.Millisecond)
	defer cancel()

	wsOut, err := exec.CommandContext(ctx, "niri", "msg", "--json", "workspaces").Output()
	if err != nil {
		return err
	}
	winOut, err := exec.CommandContext(ctx, "niri", "msg", "--json", "windows").Output()
	if err != nil {
		return err
	}
	var ws []Workspace
	if err := json.Unmarshal(wsOut, &ws); err != nil {
		return err
	}
	var wins []Window
	if err := json.Unmarshal(winOut, &wins); err != nil {
		return err
	}

	c.mu.Lock()
	c.snap.Workspaces = ws
	c.snap.Windows = wins
	c.snap.Connected = true
	c.snap.Err = ""
	notify := c.onChange
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
	return nil
}

func (c *Client) stream() error {
	cmd := exec.CommandContext(c.ctx, "niri", "msg", "--json", "event-stream")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		c.mu.Lock()
		c.snap.Connected = true
		c.snap.Err = ""
		c.applyLocked(ev)
		notify := c.onChange
		c.mu.Unlock()
		if notify != nil {
			notify()
		}
	}
	scanErr := sc.Err()
	waitErr := cmd.Wait()
	if scanErr != nil {
		return scanErr
	}
	if waitErr != nil {
		return waitErr
	}
	return fmt.Errorf("niri event stream closed")
}

func (c *Client) fail(err error) {
	c.mu.Lock()
	c.snap.Connected = false
	if err != nil {
		c.snap.Err = "niri: " + err.Error()
	}
	notify := c.onChange
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}

type event struct {
	WorkspacesChanged *struct {
		Workspaces []Workspace `json:"workspaces"`
	} `json:"WorkspacesChanged"`
	WindowsChanged *struct {
		Windows []Window `json:"windows"`
	} `json:"WindowsChanged"`
	WorkspaceActivated *struct {
		ID      int  `json:"id"`
		Focused bool `json:"focused"`
	} `json:"WorkspaceActivated"`
	WindowOpenedOrChanged *struct {
		Window Window `json:"window"`
	} `json:"WindowOpenedOrChanged"`
	WindowClosed *struct {
		ID int `json:"id"`
	} `json:"WindowClosed"`
	WindowFocusChanged *struct {
		ID *int `json:"id"`
	} `json:"WindowFocusChanged"`
	WorkspaceActiveWindowChanged *struct {
		WorkspaceID    int  `json:"workspace_id"`
		ActiveWindowID *int `json:"active_window_id"`
	} `json:"WorkspaceActiveWindowChanged"`
}

func (c *Client) applyLocked(ev event) {
	switch {
	case ev.WorkspacesChanged != nil:
		c.snap.Workspaces = ev.WorkspacesChanged.Workspaces
	case ev.WindowsChanged != nil:
		c.snap.Windows = ev.WindowsChanged.Windows
	case ev.WorkspaceActivated != nil:
		if ev.WorkspaceActivated.Focused {
			next := make([]Workspace, len(c.snap.Workspaces))
			copy(next, c.snap.Workspaces)
			for i := range next {
				next[i].IsFocused = next[i].ID == ev.WorkspaceActivated.ID
				next[i].IsActive = next[i].IsFocused
			}
			c.snap.Workspaces = next
		}
	case ev.WindowOpenedOrChanged != nil:
		w := ev.WindowOpenedOrChanged.Window
		next := make([]Window, 0, len(c.snap.Windows)+1)
		found := false
		for _, old := range c.snap.Windows {
			if old.ID == w.ID {
				next = append(next, w)
				found = true
			} else {
				next = append(next, old)
			}
		}
		if !found {
			next = append(next, w)
		}
		c.snap.Windows = next
	case ev.WindowClosed != nil:
		next := make([]Window, 0, len(c.snap.Windows))
		for _, w := range c.snap.Windows {
			if w.ID != ev.WindowClosed.ID {
				next = append(next, w)
			}
		}
		c.snap.Windows = next
	case ev.WindowFocusChanged != nil:
		id := 0
		if ev.WindowFocusChanged.ID != nil {
			id = *ev.WindowFocusChanged.ID
		}
		next := make([]Window, len(c.snap.Windows))
		copy(next, c.snap.Windows)
		for i := range next {
			next[i].IsFocused = id != 0 && next[i].ID == id
		}
		c.snap.Windows = next
	case ev.WorkspaceActiveWindowChanged != nil:
		next := make([]Workspace, len(c.snap.Workspaces))
		copy(next, c.snap.Workspaces)
		for i := range next {
			if next[i].ID == ev.WorkspaceActiveWindowChanged.WorkspaceID {
				next[i].ActiveWindowID = ev.WorkspaceActiveWindowChanged.ActiveWindowID
			}
		}
		c.snap.Workspaces = next
	}
}

func (c *Client) run(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "niri", args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

// FocusWorkspace switches to a workspace by index.
func (c *Client) FocusWorkspace(idx int) error {
	return c.run("msg", "action", "focus-workspace", strconv.Itoa(idx))
}

// FocusWorkspaceUp switches to the workspace above the focused one.
func (c *Client) FocusWorkspaceUp() error {
	return c.run("msg", "action", "focus-workspace-up")
}

// FocusWorkspaceDown switches to the workspace below the focused one.
func (c *Client) FocusWorkspaceDown() error {
	return c.run("msg", "action", "focus-workspace-down")
}

// ToggleOverview opens or closes niri's overview.
func (c *Client) ToggleOverview() error {
	return c.run("msg", "action", "toggle-overview")
}

// Spawn starts a command through niri so it inherits the compositor session.
func (c *Client) Spawn(argv ...string) error {
	args := append([]string{"msg", "action", "spawn", "--"}, argv...)
	return c.run(args...)
}

// Screenshot opens niri's screenshot UI.
func (c *Client) Screenshot() error {
	return c.run("msg", "action", "screenshot")
}

// PowerOffMonitors blanks the outputs.
func (c *Client) PowerOffMonitors() error {
	return c.run("msg", "action", "power-off-monitors")
}

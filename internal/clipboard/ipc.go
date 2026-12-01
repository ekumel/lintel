package clipboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// APIVersion is bumped when the CLI socket contract changes.
const APIVersion = 1

const clipboardSocketName = "clipboard.sock"

// Request is one JSON line sent by a CLI client.
type Request struct {
	ID     uint64          `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is the reply to a request. Result is only meaningful when OK.
type Response struct {
	ID     uint64 `json:"id,omitempty"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Result any    `json:"result,omitempty"`
}

// WatchMessage is the first reply to clipboard.watch and every event after it.
type WatchMessage struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Event  string `json:"event,omitempty"`
	Entry  *Meta  `json:"entry,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// StatusResult describes the running clipboard service.
type StatusResult struct {
	SchemaVersion int    `json:"schemaVersion"`
	Available     bool   `json:"available"`
	Error         string `json:"error,omitempty"`
	Count         int    `json:"count"`
	Bytes         int64  `json:"bytes"`
	Socket        string `json:"socket"`
}

// ListParams filters a list or search request.
type ListParams struct {
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Query  string `json:"query,omitempty"`
}

type idParams struct {
	ID uint64 `json:"id"`
}

type copyParams struct {
	ID   uint64 `json:"id,omitempty"`
	Text string `json:"text,omitempty"`
	MIME string `json:"mime,omitempty"`
}

type entryResult struct {
	Entry Entry `json:"entry"`
}

type listResult struct {
	SchemaVersion int    `json:"schemaVersion"`
	Entries       []Meta `json:"entries"`
	Count         int    `json:"count"`
}

// SocketPath is the per-user socket shared by the shell and its CLI.
func SocketPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
		return filepath.Join(dir, fmt.Sprintf("lintel-%d-clipboard.sock", os.Getuid()))
	}
	return filepath.Join(dir, "lintel", clipboardSocketName)
}

// Client is a synchronous JSON-lines client.
type Client struct {
	conn net.Conn
	dec  *json.Decoder
	enc  *json.Encoder
	mu   sync.Mutex
	next uint64
}

// Dial connects to a running lintel clipboard service.
func Dial() (*Client, error) {
	conn, err := net.DialTimeout("unix", SocketPath(), 2*time.Second)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, dec: json.NewDecoder(conn), enc: json.NewEncoder(conn)}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Call sends one request and decodes its result.
func (c *Client) Call(method string, params any, into any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	c.next++
	req := Request{ID: c.next, Method: method}
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req.Params = raw
	}
	if err := c.enc.Encode(req); err != nil {
		return err
	}
	var res struct {
		ID     uint64          `json:"id"`
		OK     bool            `json:"ok"`
		Error  string          `json:"error,omitempty"`
		Result json.RawMessage `json:"result,omitempty"`
	}
	if err := c.dec.Decode(&res); err != nil {
		return err
	}
	if !res.OK {
		if res.Error == "" {
			res.Error = "剪贴板服务返回错误"
		}
		return errors.New(res.Error)
	}
	if into != nil && len(res.Result) > 0 {
		return json.Unmarshal(res.Result, into)
	}
	return nil
}

// Watch subscribes to new clipboard entries. cancel stops the subscription.
func (c *Client) Watch() (<-chan WatchMessage, func(), error) {
	c.mu.Lock()
	c.next++
	req := Request{ID: c.next, Method: "clipboard.watch"}
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := c.enc.Encode(req); err != nil {
		c.mu.Unlock()
		return nil, nil, err
	}
	c.mu.Unlock()
	var first WatchMessage
	if err := c.dec.Decode(&first); err != nil {
		return nil, nil, err
	}
	_ = c.conn.SetDeadline(time.Time{})
	if !first.OK {
		if first.Error == "" {
			first.Error = "剪贴板服务返回错误"
		}
		return nil, nil, errors.New(first.Error)
	}
	out := make(chan WatchMessage, 8)
	go func() {
		defer close(out)
		for {
			var msg WatchMessage
			if err := c.dec.Decode(&msg); err != nil {
				return
			}
			select {
			case out <- msg:
			default:
			}
		}
	}()
	return out, func() { _ = c.conn.Close() }, nil
}

// IsUnavailable reports whether an error means the shell is not running.
func IsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return errors.Is(op.Err, syscall.ENOENT) || errors.Is(op.Err, syscall.ECONNREFUSED)
	}
	return false
}

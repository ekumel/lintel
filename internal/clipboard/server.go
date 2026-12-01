package clipboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ekumel/lintel/internal/logx"
)

// Server exposes a Manager over a per-user Unix socket.
type Server struct {
	m       *Manager
	ln      net.Listener
	path    string
	done    chan struct{}
	wg      sync.WaitGroup
	onPanel func()
	once    sync.Once
}

// NewServer starts listening on SocketPath. A stale socket is replaced.
func NewServer(m *Manager) (*Server, error) {
	path := SocketPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("clipboard: create socket dir: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("clipboard: listen: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	s := &Server{m: m, ln: ln, path: path, done: make(chan struct{})}
	s.wg.Add(1)
	go s.accept()
	return s, nil
}

// OnPanel installs the callback used by "lintel clipboard panel".
func (s *Server) OnPanel(fn func()) { s.onPanel = fn }

// Close stops the listener and removes the socket.
func (s *Server) Close() {
	s.once.Do(func() {
		close(s.done)
		_ = s.ln.Close()
		s.wg.Wait()
		_ = os.Remove(s.path)
	})
}

func (s *Server) accept() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			select {
			case <-s.done:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			logx.Warnf("剪贴板 socket 接受失败: %v", err)
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(conn)
		}()
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		var req Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Time{})
		if req.Method == "clipboard.watch" {
			s.watch(conn, enc, req)
			return
		}
		res := s.dispatch(req)
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := enc.Encode(res); err != nil {
			return
		}
		_ = conn.SetWriteDeadline(time.Time{})
	}
}

func (s *Server) dispatch(req Request) Response {
	res := Response{ID: req.ID}
	result, err := s.handleMethod(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = true
	res.Result = result
	return res
}

func (s *Server) handleMethod(req Request) (any, error) {
	switch req.Method {
	case "clipboard.list", "clipboard.search":
		var p ListParams
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				return nil, fmt.Errorf("参数无效: %w", err)
			}
		}
		if p.Limit <= 0 {
			p.Limit = 100
		}
		if p.Limit > 1000 {
			p.Limit = 1000
		}
		if p.Offset < 0 {
			p.Offset = 0
		}
		query := strings.ToLower(strings.TrimSpace(p.Query))
		if req.Method == "clipboard.search" && query == "" {
			return nil, errors.New("搜索需要关键词")
		}
		all := s.m.List()
		filtered := make([]Meta, 0, len(all))
		for _, e := range all {
			if query != "" && !strings.Contains(strings.ToLower(e.Preview), query) && !strings.Contains(strings.ToLower(e.MIME), query) {
				continue
			}
			filtered = append(filtered, e)
		}
		total := len(filtered)
		if p.Offset > len(filtered) {
			p.Offset = len(filtered)
		}
		filtered = filtered[p.Offset:]
		if len(filtered) > p.Limit {
			filtered = filtered[:p.Limit]
		}
		return listResult{SchemaVersion: APIVersion, Entries: filtered, Count: total}, nil
	case "clipboard.get":
		var p idParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, fmt.Errorf("参数无效: %w", err)
		}
		e, ok := s.m.Get(p.ID)
		if !ok {
			return nil, fmt.Errorf("条目 %d 不存在", p.ID)
		}
		return entryResult{Entry: e}, nil
	case "clipboard.copy":
		var p copyParams
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				return nil, fmt.Errorf("参数无效: %w", err)
			}
		}
		if p.ID != 0 {
			if err := s.m.CopyEntry(p.ID); err != nil {
				return nil, err
			}
			e, _ := s.m.Get(p.ID)
			return entryResult{Entry: e}, nil
		}
		if p.Text == "" {
			return nil, errors.New("没有可复制的内容")
		}
		mime := p.MIME
		if mime == "" {
			mime = "text/plain;charset=utf-8"
		}
		if err := s.m.CopyTextAs(p.Text, mime); err != nil {
			return nil, err
		}
		return map[string]any{"copied": true, "mime": mime, "size": len(p.Text)}, nil
	case "clipboard.paste":
		var p idParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, fmt.Errorf("参数无效: %w", err)
		}
		e, ok := s.m.Get(p.ID)
		if !ok {
			return nil, fmt.Errorf("条目 %d 不存在", p.ID)
		}
		return entryResult{Entry: e}, nil
	case "clipboard.delete":
		var p idParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, fmt.Errorf("参数无效: %w", err)
		}
		if !s.m.Delete(p.ID) {
			return nil, fmt.Errorf("条目 %d 不存在", p.ID)
		}
		return map[string]bool{"deleted": true}, nil
	case "clipboard.clear":
		s.m.Clear()
		return map[string]bool{"cleared": true}, nil
	case "clipboard.status":
		errText := ""
		if err := s.m.Err(); err != nil {
			errText = err.Error()
		}
		return StatusResult{
			SchemaVersion: APIVersion,
			Available:     s.m.Available(),
			Error:         errText,
			Count:         s.m.Count(),
			Bytes:         int64(s.m.Bytes()),
			Socket:        s.path,
		}, nil
	case "clipboard.panel":
		if s.onPanel == nil {
			return nil, errors.New("面板不可用")
		}
		s.onPanel()
		return map[string]bool{"opened": true}, nil
	default:
		return nil, fmt.Errorf("未知方法 %q", req.Method)
	}
}

func (s *Server) watch(conn net.Conn, enc *json.Encoder, req Request) {
	ch, cancel := s.m.Subscribe()
	defer cancel()
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := enc.Encode(WatchMessage{OK: true}); err != nil {
		return
	}
	gone := make(chan struct{})
	go func() {
		var b [1]byte
		_, _ = conn.Read(b[:])
		close(gone)
	}()
	for {
		select {
		case <-s.done:
			return
		case <-gone:
			return
		case meta, ok := <-ch:
			if !ok {
				_ = enc.Encode(WatchMessage{OK: true, Event: "closed", Reason: "服务已停止"})
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := enc.Encode(WatchMessage{OK: true, Event: "added", Entry: &meta}); err != nil {
				return
			}
		}
	}
}

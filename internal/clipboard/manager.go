package clipboard

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Options bounds the in-memory history.
type Options struct {
	MaxEntries int
	MaxBytes   int
}

// Manager owns the clipboard connection, the history and the copy queue.
type Manager struct {
	mu       sync.Mutex
	store    *Store
	state    *wlState
	err      error
	closed   bool
	onChange func()
	watchers map[chan Meta]struct{}
	ownHash  [32]byte
	ownUntil time.Time

	done      chan struct{}
	stopped   chan struct{}
	cmd       chan copyCommand
	closeOnce sync.Once
}

type copyCommand struct {
	data []byte
	mime string
	done chan error
}

// NewManager connects to Wayland and starts the event loop. When the
// connection or protocol is unavailable it returns a manager plus the error;
// the manager still answers status/list with an empty history.
func NewManager(opts Options) (*Manager, error) {
	m := &Manager{
		store:    NewStore(),
		done:     make(chan struct{}),
		stopped:  make(chan struct{}),
		cmd:      make(chan copyCommand, 4),
		watchers: make(map[chan Meta]struct{}),
	}
	m.store.SetLimits(opts.MaxEntries, opts.MaxBytes)

	st, err := newWLState(m)
	if err != nil {
		m.err = err
		close(m.stopped)
		return m, err
	}
	m.state = st
	go st.run()
	return m, nil
}

// Available reports whether the Wayland clipboard is usable.
func (m *Manager) Available() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state != nil && m.err == nil && !m.closed
}

// Err returns why the clipboard is unavailable, if it is.
func (m *Manager) Err() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("clipboard: history is disabled")
	}
	return m.err
}

// OnChange registers a callback for history mutations. It runs on the
// protocol or caller goroutine; callers must hop to the UI thread themselves.
func (m *Manager) OnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// List returns the current history newest first.
func (m *Manager) List() []Meta { return m.store.List() }

// Entries returns a snapshot including the original bytes.
func (m *Manager) Entries() []Entry { return m.store.Entries() }

// Get returns one entry with its payload.
func (m *Manager) Get(id uint64) (Entry, bool) { return m.store.Get(id) }

// Delete removes one entry.
func (m *Manager) Delete(id uint64) bool {
	ok := m.store.Delete(id)
	if ok {
		m.notify()
	}
	return ok
}

// Clear removes every entry.
func (m *Manager) Clear() {
	m.store.Clear()
	m.notify()
}

// Count returns the number of entries.
func (m *Manager) Count() int { return m.store.Count() }

// Bytes returns the payload bytes currently retained.
func (m *Manager) Bytes() int { return m.store.Bytes() }

// CopyText writes text to the clipboard and adds it to the history.
func (m *Manager) CopyText(text string) error {
	return m.CopyTextAs(text, "text/plain;charset=utf-8")
}

// CopyTextAs copies text with an explicit MIME type.
func (m *Manager) CopyTextAs(text, mime string) error {
	if text == "" {
		return errors.New("clipboard: empty text")
	}
	if mime == "" {
		mime = "text/plain;charset=utf-8"
	}
	data := []byte(text)
	kind := KindForMIME(mime)
	if e, ok := m.store.Add(kind, mime, data); ok {
		m.markOwn(e.Hash)
		m.publish(e)
	}
	m.notify()
	return m.copy(data, mime)
}

// CopyEntry writes an existing entry back to the clipboard.
func (m *Manager) CopyEntry(id uint64) error {
	e, ok := m.store.Get(id)
	if !ok {
		return fmt.Errorf("clipboard: entry %d not found", id)
	}
	if e, ok := m.store.Add(e.Kind, e.MIME, e.Data); ok {
		m.markOwn(e.Hash)
		m.publish(e)
	}
	m.notify()
	return m.copy(e.Data, e.MIME)
}

func (m *Manager) copy(data []byte, mime string) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("clipboard: history is disabled")
	}
	if m.state == nil || m.err != nil {
		err := m.err
		m.mu.Unlock()
		if err == nil {
			err = errors.New("clipboard: unavailable")
		}
		return err
	}
	state := m.state
	m.mu.Unlock()

	cmd := copyCommand{data: data, mime: mime, done: make(chan error, 1)}
	select {
	case state.m.cmd <- cmd:
	case <-time.After(2 * time.Second):
		return errors.New("clipboard: copy queue is full")
	case <-m.done:
		return errors.New("clipboard: history is disabled")
	}
	select {
	case err := <-cmd.done:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("clipboard: copy timed out")
	case <-m.done:
		return errors.New("clipboard: history is disabled")
	}
}

func (m *Manager) add(kind Kind, mime string, data []byte) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	e, ok := m.store.Add(kind, mime, data)
	if !ok {
		return
	}
	// The compositor echoes the selection we just set. Do not publish that
	// echo as a second "added" event; the local copy already published it.
	m.mu.Lock()
	own := !m.ownUntil.IsZero() && time.Now().Before(m.ownUntil) && e.Hash == m.ownHash
	if own {
		m.ownHash = [32]byte{}
		m.ownUntil = time.Time{}
	}
	m.mu.Unlock()
	if own {
		return
	}
	m.publish(e)
	m.notify()
}

// markOwn remembers the payload of a local copy so its selection echo is
// not reported twice to watchers.
func (m *Manager) markOwn(hash [32]byte) {
	m.mu.Lock()
	m.ownHash = hash
	m.ownUntil = time.Now().Add(2 * time.Second)
	m.mu.Unlock()
}

// Subscribe receives one Meta for every newly added or refreshed entry. The
// cancel function must be called when the consumer stops.
func (m *Manager) Subscribe() (<-chan Meta, func()) {
	ch := make(chan Meta, 16)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	m.watchers[ch] = struct{}{}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		if _, ok := m.watchers[ch]; ok {
			delete(m.watchers, ch)
			close(ch)
		}
		m.mu.Unlock()
	}
}

func (m *Manager) publish(e Entry) {
	meta := e.Meta()
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range m.watchers {
		select {
		case ch <- meta:
		default:
		}
	}
}

func (m *Manager) notify() {
	m.mu.Lock()
	fn := m.onChange
	closed := m.closed
	m.mu.Unlock()
	if fn != nil && !closed {
		fn()
	}
}

// Close stops the event loop and drops the history.
func (m *Manager) Close() {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		state := m.state
		m.mu.Unlock()
		close(m.done)
		if state != nil {
			select {
			case <-m.stopped:
			case <-time.After(time.Second):
			}
		}
		m.store.Clear()
		m.mu.Lock()
		for ch := range m.watchers {
			delete(m.watchers, ch)
			close(ch)
		}
		m.mu.Unlock()
	})
}

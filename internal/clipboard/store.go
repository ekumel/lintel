package clipboard

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"sync"
	"time"
)

// Kind classifies one clipboard entry.
type Kind string

const (
	KindText  Kind = "text"
	KindImage Kind = "image"
	KindFiles Kind = "files"
)

// Entry is one clipboard history record. Data keeps the exact bytes the
// source offered; Preview is only for display.
type Entry struct {
	ID      uint64    `json:"id"`
	Kind    Kind      `json:"kind"`
	MIME    string    `json:"mime"`
	Data    []byte    `json:"data,omitempty"`
	Preview string    `json:"preview"`
	Created time.Time `json:"created"`
	Size    int       `json:"size"`
	Hash    [32]byte  `json:"-"`
}

// Meta is the part of an entry the panel and list commands need.
type Meta struct {
	ID      uint64    `json:"id"`
	Kind    Kind      `json:"kind"`
	MIME    string    `json:"mime"`
	Preview string    `json:"preview"`
	Created time.Time `json:"created"`
	Size    int       `json:"size"`
}

// Meta returns the display-only view of an entry.
func (e Entry) Meta() Meta {
	return Meta{
		ID:      e.ID,
		Kind:    e.Kind,
		MIME:    e.MIME,
		Preview: e.Preview,
		Created: e.Created,
		Size:    e.Size,
	}
}

// Store keeps the bounded, in-memory clipboard history.
type Store struct {
	mu         sync.Mutex
	entries    []Entry
	bytes      int
	nextID     uint64
	maxEntries int
	maxBytes   int
}

// NewStore returns a store with the defaults of this version.
func NewStore() *Store {
	return &Store{maxEntries: 100, maxBytes: 16 << 20}
}

// SetLimits replaces the entry and byte limits. Values <= 0 keep the default.
func (s *Store) SetLimits(maxEntries, maxBytes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if maxEntries > 0 {
		s.maxEntries = maxEntries
	}
	if maxBytes > 0 {
		s.maxBytes = maxBytes
	}
	s.evictLocked()
}

// Add inserts or refreshes one entry. A duplicate hash moves the existing
// entry to the front instead of storing the bytes twice.
func (s *Store) Add(kind Kind, mime string, data []byte) (Entry, bool) {
	if len(data) == 0 || len(data) > MaxEntrySize(kind) {
		return Entry{}, false
	}
	hash := hashData(mime, data)
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		if s.entries[i].Hash == hash {
			e := s.entries[i]
			e.Created = now
			if i > 0 {
				copy(s.entries[1:i+1], s.entries[0:i])
				s.entries[0] = e
			}
			return e, true
		}
	}

	s.nextID++
	e := Entry{
		ID:      s.nextID,
		Kind:    kind,
		MIME:    mime,
		Data:    data,
		Preview: Preview(kind, mime, data),
		Created: now,
		Size:    len(data),
		Hash:    hash,
	}
	s.entries = append(s.entries, Entry{})
	copy(s.entries[1:], s.entries[:len(s.entries)-1])
	s.entries[0] = e
	s.bytes += len(data)
	s.evictLocked()
	return e, true
}

// MaxEntrySize is the largest payload accepted for one kind.
func MaxEntrySize(kind Kind) int {
	if kind == KindImage {
		return 8 << 20
	}
	return 1 << 20
}

// List returns the current entries without payloads, newest first.
func (s *Store) List() []Meta {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Meta, len(s.entries))
	for i, e := range s.entries {
		out[i] = e.Meta()
	}
	return out
}

// Entries returns a snapshot including the original bytes. The panel needs
// them for image thumbnails and for previewing a copied entry.
func (s *Store) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, 0, len(s.entries))
	for _, e := range s.entries {
		out = append(out, e)
	}
	return out
}

// Get returns one entry, including its payload and preview.
func (s *Store) Get(id uint64) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Delete removes one entry.
func (s *Store) Delete(id uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.entries {
		if e.ID != id {
			continue
		}
		s.bytes -= len(e.Data)
		copy(s.entries[i:], s.entries[i+1:])
		s.entries = s.entries[:len(s.entries)-1]
		return true
	}
	return false
}

// Clear drops every entry but keeps the next ID monotonic.
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	s.bytes = 0
}

// Count returns the number of stored entries.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// Bytes returns the total payload size currently stored.
func (s *Store) Bytes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bytes
}

func (s *Store) evictLocked() {
	for len(s.entries) > s.maxEntries || s.bytes > s.maxBytes {
		if len(s.entries) == 0 {
			s.bytes = 0
			return
		}
		last := s.entries[len(s.entries)-1]
		s.bytes -= len(last.Data)
		s.entries = s.entries[:len(s.entries)-1]
	}
}

func hashData(mime string, data []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte(mime))
	h.Write([]byte{0})
	h.Write(data)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// ChooseMIME picks the best type from the offers of one selection. The order
// favours exact bytes over rendered text: files, then images, then UTF-8.
func ChooseMIME(offers []string) (string, bool) {
	priority := []string{
		"text/uri-list",
		"image/png",
		"image/jpeg",
		"image/webp",
		"text/plain;charset=utf-8",
		"text/plain",
		"UTF8_STRING",
	}
	for _, want := range priority {
		for _, offer := range offers {
			if strings.EqualFold(strings.TrimSpace(offer), want) {
				return want, true
			}
		}
	}
	// Some sources only offer a different text charset. Keep it rather than
	// dropping the copy, but only when it is plainly text.
	for _, offer := range offers {
		m := strings.ToLower(strings.TrimSpace(offer))
		if strings.HasPrefix(m, "text/plain;charset=") {
			return offer, true
		}
	}
	return "", false
}

// Sensitive reports whether the source marked the selection as a password.
func Sensitive(offers []string) bool {
	for _, offer := range offers {
		if strings.EqualFold(strings.TrimSpace(offer), "x-kde-passwordManagerHint") {
			return true
		}
	}
	return false
}

// KindForMIME maps a selected MIME type to the history kind.
func KindForMIME(mime string) Kind {
	m := strings.ToLower(mime)
	switch {
	case m == "text/uri-list":
		return KindFiles
	case strings.HasPrefix(m, "image/"):
		return KindImage
	default:
		return KindText
	}
}

// OfferMIMEs returns the types lintel offers when it writes an entry back.
func OfferMIMEs(mime string, kind Kind) []string {
	switch kind {
	case KindImage:
		return []string{mime}
	case KindFiles:
		return []string{"text/uri-list"}
	default:
		return []string{
			"text/plain;charset=utf-8",
			"text/plain",
			"UTF8_STRING",
			"STRING",
			"TEXT",
		}
	}
}

// Preview produces the one-line label shown by the panel and CLI.
func Preview(kind Kind, mime string, data []byte) string {
	switch kind {
	case KindFiles:
		if p := uriPreview(data); p != "" {
			return p
		}
		return "文件列表"
	case KindImage:
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			return fmt.Sprintf("图像 %d×%d", cfg.Width, cfg.Height)
		}
		return fmt.Sprintf("图像 · %s", FormatSize(len(data)))
	default:
		return textPreview(data)
	}
}

func textPreview(data []byte) string {
	s := strings.ToValidUTF8(string(data), "�")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "空文本"
	}
	r := []rune(s)
	if len(r) > 200 {
		s = string(r[:199]) + "…"
	}
	return s
}

func uriPreview(data []byte) string {
	var names []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "file://")
		line = strings.TrimSuffix(line, "\r")
		if line != "" {
			names = append(names, line)
		}
	}
	if len(names) == 0 {
		return ""
	}
	if len(names) > 2 {
		return fmt.Sprintf("%s 等 %d 项", names[0], len(names))
	}
	return strings.Join(names, "、")
}

// FormatSize renders a byte count for the panel and CLI.
func FormatSize(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

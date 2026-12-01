package mpris

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Error is an error reply from the bus.
type Error struct {
	Name string
	Text string
}

func (e *Error) Error() string {
	if e.Text == "" {
		return e.Name
	}
	return e.Name + ": " + e.Text
}

// Bus is a connection to the session bus.
type Bus struct {
	conn   net.Conn
	reader *bufio.Reader

	mu      sync.Mutex
	serial  uint32
	pending map[uint32]chan result
	handler func(*Message)
	method  func(*Message) (string, []any, error)
	unique  string
	closed  bool
	done    chan struct{}
	doneOne sync.Once
}

type result struct {
	msg *Message
	err error
}

// Dial connects to the session bus and completes the handshake.
func Dial(ctx context.Context) (*Bus, error) {
	conn, err := dialBus(ctx)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	br := bufio.NewReader(conn)
	if err := authenticate(conn, br); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	b := &Bus{
		conn:    conn,
		reader:  br,
		pending: make(map[uint32]chan result),
		done:    make(chan struct{}),
	}
	go b.readLoop()

	body, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "Hello", "")
	if err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("bus hello: %w", err)
	}
	if len(body) > 0 {
		b.unique, _ = body[0].(string)
	}
	return b, nil
}

// Unique is the bus name the connection was assigned.
func (b *Bus) Unique() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.unique
}

// SetSignalHandler sets the function that receives signals. It runs in the
// connection's read goroutine, so it must not block.
func (b *Bus) SetSignalHandler(fn func(*Message)) {
	b.mu.Lock()
	b.handler = fn
	b.mu.Unlock()
}

// MethodError is an error a method handler wants to send back. An empty
// Name becomes org.freedesktop.DBus.Error.InvalidArgs.
type MethodError struct {
	Name string
	Text string
}

func (e *MethodError) Error() string {
	if e.Text == "" {
		return e.Name
	}
	return e.Name + ": " + e.Text
}

// SetMethodHandler answers method calls that arrive on this connection,
// which lets a process offer its own service on the bus. The handler runs
// in the read goroutine, so it must not block or call back into the bus; it
// returns the signature and body of the reply, or an error to reply with.
func (b *Bus) SetMethodHandler(fn func(*Message) (string, []any, error)) {
	b.mu.Lock()
	b.method = fn
	b.mu.Unlock()
}

// Emit sends a signal from this connection.
func (b *Bus) Emit(path, iface, member, sig string, args ...any) error {
	return b.write(&Message{
		typ:    signalMsg,
		path:   path,
		iface:  iface,
		member: member,
		sig:    sig,
		body:   args,
	})
}

// Done is closed once the connection fails or is closed.
func (b *Bus) Done() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.done
}

func (b *Bus) closeDoneLocked() {
	b.doneOne.Do(func() {
		if b.done != nil {
			close(b.done)
		}
	})
}

// Close ends the connection.
func (b *Bus) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	err := b.conn.Close()
	pending := b.pending
	b.pending = nil
	b.closeDoneLocked()
	b.mu.Unlock()
	for _, ch := range pending {
		ch <- result{err: errors.New("bus closed")}
	}
	return err
}

// Call makes a method call and waits for its reply, decoding the body into
// the arguments of the method's out signature.
func (b *Bus) Call(ctx context.Context, dest, path, iface, member, sig string, args ...any) ([]any, error) {
	msg, err := b.roundTrip(ctx, &Message{
		typ:         methodCall,
		destination: dest,
		path:        path,
		iface:       iface,
		member:      member,
		sig:         sig,
		body:        args,
	})
	if err != nil {
		return nil, err
	}
	if msg.typ == errorReply {
		text := ""
		if len(msg.body) > 0 {
			text, _ = msg.body[0].(string)
		}
		return nil, &Error{Name: msg.errorName, Text: text}
	}
	return msg.body, nil
}

// AddMatch subscribes to the signals matching the rule.
func (b *Bus) AddMatch(ctx context.Context, rule string) error {
	_, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "AddMatch", "s", rule)
	return err
}

// ListNames returns every bus name on the connection.
func (b *Bus) ListNames(ctx context.Context) ([]string, error) {
	body, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "ListNames", "")
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, nil
	}
	values, ok := body[0].([]any)
	if !ok {
		return nil, fmt.Errorf("bus names: unexpected %T", body[0])
	}
	names := make([]string, 0, len(values))
	for _, value := range values {
		if name, ok := value.(string); ok {
			names = append(names, name)
		}
	}
	return names, nil
}

// GetAll reads every property of the interface on the object, as the
// standard org.freedesktop.DBus.Properties interface returns them.
func (b *Bus) GetAll(ctx context.Context, dest, path, iface string) (map[string]any, error) {
	body, err := b.Call(ctx, dest, path, "org.freedesktop.DBus.Properties", "GetAll", "s", iface)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, nil
	}
	props, ok := body[0].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("properties: unexpected %T", body[0])
	}
	return props, nil
}

// Get reads one property.
func (b *Bus) Get(ctx context.Context, dest, path, iface, prop string) (any, error) {
	body, err := b.Call(ctx, dest, path, "org.freedesktop.DBus.Properties", "Get", "ss", iface, prop)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, errors.New("properties: empty reply")
	}
	return body[0], nil
}

func (b *Bus) roundTrip(ctx context.Context, m *Message) (*Message, error) {
	ch, err := b.send(m)
	if err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.msg, r.err
	case <-ctx.Done():
		b.forget(m.serial)
		return nil, ctx.Err()
	}
}

// send assigns a serial, registers the reply channel and writes the
// message.
func (b *Bus) send(m *Message) (chan result, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan result, 1)
	if err := b.writeLocked(m); err != nil {
		return nil, err
	}
	if b.pending == nil {
		b.pending = make(map[uint32]chan result)
	}
	b.pending[m.serial] = ch
	return ch, nil
}

// write sends a message that gets no reply, as a signal or a method return
// does.
func (b *Bus) write(m *Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.writeLocked(m)
}

func (b *Bus) writeLocked(m *Message) error {
	if b.closed {
		return errors.New("bus closed")
	}
	b.serial++
	m.serial = b.serial
	data, err := marshalMessage(m)
	if err != nil {
		return err
	}
	_, err = b.conn.Write(data)
	return err
}

func (b *Bus) forget(serial uint32) {
	b.mu.Lock()
	delete(b.pending, serial)
	b.mu.Unlock()
}

func (b *Bus) readLoop() {
	for {
		msg, err := b.readMessage()
		if err != nil {
			b.fail(err)
			return
		}
		b.dispatch(msg)
	}
}

func (b *Bus) dispatch(m *Message) {
	if m.typ == methodCall {
		b.mu.Lock()
		handler, closed := b.method, b.closed
		b.mu.Unlock()
		if handler != nil && !closed && m.flags&1 == 0 {
			sig, body, err := handler(m)
			if err != nil {
				name := "org.freedesktop.DBus.Error.InvalidArgs"
				var methodErr *MethodError
				if errors.As(err, &methodErr) {
					if methodErr.Name != "" {
						name = methodErr.Name
					}
				}
				_ = b.write(&Message{
					typ:         errorReply,
					replySerial: m.serial,
					destination: m.sender,
					errorName:   name,
					sig:         "s",
					body:        []any{err.Error()},
				})
				return
			}
			_ = b.write(&Message{
				typ:         methodReturn,
				replySerial: m.serial,
				destination: m.sender,
				sig:         sig,
				body:        body,
			})
		}
		return
	}
	if m.typ == signalMsg {
		b.mu.Lock()
		handler := b.handler
		b.mu.Unlock()
		if handler != nil {
			handler(m)
		}
		return
	}
	b.mu.Lock()
	ch := b.pending[m.replySerial]
	delete(b.pending, m.replySerial)
	b.mu.Unlock()
	if ch != nil {
		ch <- result{msg: m}
	}
}

func (b *Bus) fail(err error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	pending := b.pending
	b.pending = nil
	b.closeDoneLocked()
	b.mu.Unlock()
	for _, ch := range pending {
		ch <- result{err: err}
	}
}

func (b *Bus) readMessage() (*Message, error) {
	head := make([]byte, 16)
	if _, err := io.ReadFull(b.reader, head); err != nil {
		return nil, err
	}
	if head[0] != 'l' {
		return nil, fmt.Errorf("unsupported byte order %q", string(head[0]))
	}
	bodyLen := int(binary.LittleEndian.Uint32(head[4:]))
	if bodyLen > MaxMessageSize {
		return nil, fmt.Errorf("message body of %d bytes is too large", bodyLen)
	}
	fieldsLen := int(binary.LittleEndian.Uint32(head[12:]))
	bodyAt := alignUp(16+fieldsLen, 8)
	rest := make([]byte, bodyAt+bodyLen-16)
	if _, err := io.ReadFull(b.reader, rest); err != nil {
		return nil, err
	}
	msg, _, err := unmarshalMessage(append(head, rest...))
	return msg, err
}

// MaxMessageSize caps the body of a message read from the bus, so a
// malformed or hostile sender cannot make lintel allocate without bound.
const MaxMessageSize = 16 << 20

// RequestName asks the bus for a well-known name. The reply is 1 when this
// connection is the primary owner, 2 when it is queued, 3 when another
// owner exists and 4 when this connection already owns the name.
func (b *Bus) RequestName(ctx context.Context, name string, flags uint32) (uint32, error) {
	body, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "RequestName", "su", name, flags)
	if err != nil {
		return 0, err
	}
	if len(body) == 0 {
		return 0, errors.New("RequestName returned no result")
	}
	code, ok := body[0].(uint32)
	if !ok {
		return 0, fmt.Errorf("RequestName returned %T", body[0])
	}
	return code, nil
}

// ReleaseName gives a well-known name back to the bus.
func (b *Bus) ReleaseName(ctx context.Context, name string) (uint32, error) {
	body, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "ReleaseName", "s", name)
	if err != nil {
		return 0, err
	}
	if len(body) == 0 {
		return 0, errors.New("ReleaseName returned no result")
	}
	code, ok := body[0].(uint32)
	if !ok {
		return 0, fmt.Errorf("ReleaseName returned %T", body[0])
	}
	return code, nil
}

// GetNameOwner returns the unique name that owns a well-known name.
func (b *Bus) GetNameOwner(ctx context.Context, name string) (string, error) {
	body, err := b.Call(ctx, "org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "GetNameOwner", "s", name)
	if err != nil {
		return "", err
	}
	if len(body) == 0 {
		return "", errors.New("GetNameOwner returned no result")
	}
	owner, ok := body[0].(string)
	if !ok {
		return "", fmt.Errorf("GetNameOwner returned %T", body[0])
	}
	return owner, nil
}

// authenticate completes the SASL handshake a unix socket bus expects.
func authenticate(conn net.Conn, br *bufio.Reader) error {
	if _, err := conn.Write([]byte{0}); err != nil {
		return err
	}
	uid := hexUID()
	if err := writeLine(conn, "AUTH EXTERNAL "+uid); err != nil {
		return err
	}
	line, err := readLine(br)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "OK ") {
		if err := writeLine(conn, "AUTH ANONYMOUS"); err != nil {
			return err
		}
		line, err = readLine(br)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, "OK ") {
			return fmt.Errorf("bus rejected authentication: %s", line)
		}
	}
	return writeLine(conn, "BEGIN")
}

// hexUID is the decimal user id in hex, which is how EXTERNAL carries it.
func hexUID() string {
	uid := strconv.Itoa(os.Getuid())
	return fmt.Sprintf("%x", []byte(uid))
}

func writeLine(conn net.Conn, line string) error {
	_, err := io.WriteString(conn, line+"\r\n")
	return err
}

func readLine(br *bufio.Reader) (string, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// dialBus connects to the first usable session bus address.
func dialBus(ctx context.Context) (net.Conn, error) {
	addresses, err := busAddresses()
	if err != nil {
		return nil, err
	}
	var lastErr error
	d := net.Dialer{}
	for _, address := range addresses {
		network, target, err := splitAddress(address)
		if err != nil {
			lastErr = err
			continue
		}
		conn, err := d.DialContext(ctx, network, target)
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no session bus address")
	}
	return nil, lastErr
}

func busAddresses() ([]string, error) {
	if env := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); env != "" {
		var out []string
		for _, part := range strings.Split(env, ";") {
			if part != "" {
				out = append(out, part)
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return []string{"unix:path=" + dir + "/bus"}, nil
	}
	return nil, errors.New("no session bus address")
}

// splitAddress turns one D-Bus address into a network and address pair.
func splitAddress(address string) (string, string, error) {
	scheme, rest, ok := strings.Cut(address, ":")
	if !ok || scheme != "unix" {
		return "", "", fmt.Errorf("unsupported bus address %q", address)
	}
	params := map[string]string{}
	for _, field := range splitUnescaped(rest) {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		decoded, err := url.PathUnescape(value)
		if err != nil {
			return "", "", err
		}
		params[key] = decoded
	}
	if path := params["path"]; path != "" {
		return "unix", path, nil
	}
	if name := params["abstract"]; name != "" {
		return "unix", "\x00" + name, nil
	}
	if params["runtime"] == "yes" {
		if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
			return "unix", dir + "/bus", nil
		}
	}
	return "", "", fmt.Errorf("unsupported bus address %q", address)
}

// splitUnescaped splits on commas that are not percent-escaped.
func splitUnescaped(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

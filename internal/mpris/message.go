// Package mpris reads and controls MPRIS media players over the session
// bus. It carries a small D-Bus client: the handshake over a unix socket,
// message encoding and decoding, method calls and signal subscriptions.
// Only what lintel needs is implemented.
package mpris

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
)

// messageType is the D-Bus message type.
type messageType byte

const (
	methodCall   messageType = 1
	methodReturn messageType = 2
	errorReply   messageType = 3
	signalMsg    messageType = 4
)

// Header field codes, as numbered by the D-Bus specification.
const (
	fieldPath        byte = 1
	fieldInterface   byte = 2
	fieldMember      byte = 3
	fieldErrorName   byte = 4
	fieldReplySerial byte = 5
	fieldDestination byte = 6
	fieldSender      byte = 7
	fieldSignature   byte = 8
)

// Variant is a value labelled with its own signature, as D-Bus variants
// carry. Calls that need one pass a Variant; decoded variants come back
// unwrapped.
type Variant struct {
	Sig   string
	Value any
}

// Message is a D-Bus message: a method call, its return, an error or a
// signal.
type Message struct {
	typ    messageType
	flags  byte
	serial uint32

	path        string
	iface       string
	member      string
	errorName   string
	destination string
	sender      string
	replySerial uint32

	sig  string
	body []any
}

// Signal reports whether the message is a signal.
func (m *Message) Signal() bool { return m.typ == signalMsg }

// Sender is the unique bus name the message came from.
func (m *Message) Sender() string { return m.sender }

// Path is the object path the message is about.
func (m *Message) Path() string { return m.path }

// Interface is the interface of the message.
func (m *Message) Interface() string { return m.iface }

// Member is the method or signal name.
func (m *Message) Member() string { return m.member }

// ErrorName is the error name of an error reply.
func (m *Message) ErrorName() string { return m.errorName }

// Body is the decoded arguments, in order.
func (m *Message) Body() []any { return m.body }

// Signature is the signature of Body.
func (m *Message) Signature() string { return m.sig }

// dtype is one complete D-Bus type: a basic code, or an array, struct or
// dictionary of other types.
type dtype struct {
	code   byte
	elem   *dtype
	fields []*dtype
}

// parseTypes parses a signature into its complete types.
func parseTypes(sig string) ([]*dtype, error) {
	var out []*dtype
	for sig != "" {
		t, rest, err := parseType(sig)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		sig = rest
	}
	return out, nil
}

func parseType(sig string) (*dtype, string, error) {
	if sig == "" {
		return nil, "", errors.New("empty signature")
	}
	switch c := sig[0]; c {
	case 'y', 'b', 'n', 'q', 'i', 'u', 'x', 't', 'd', 'h', 's', 'o', 'g', 'v':
		return &dtype{code: c}, sig[1:], nil
	case 'a':
		elem, rest, err := parseType(sig[1:])
		if err != nil {
			return nil, "", err
		}
		return &dtype{code: 'a', elem: elem}, rest, nil
	case '(':
		t := &dtype{code: '('}
		rest := sig[1:]
		for {
			if rest == "" {
				return nil, "", errors.New("unterminated struct")
			}
			if rest[0] == ')' {
				return t, rest[1:], nil
			}
			f, next, err := parseType(rest)
			if err != nil {
				return nil, "", err
			}
			t.fields = append(t.fields, f)
			rest = next
		}
	case '{':
		if len(sig) < 2 {
			return nil, "", errors.New("unterminated dict entry")
		}
		key, rest, err := parseType(sig[1:])
		if err != nil {
			return nil, "", err
		}
		val, rest, err := parseType(rest)
		if err != nil {
			return nil, "", err
		}
		if rest == "" || rest[0] != '}' {
			return nil, "", errors.New("unterminated dict entry")
		}
		return &dtype{code: '{', fields: []*dtype{key, val}}, rest[1:], nil
	default:
		return nil, "", fmt.Errorf("unknown type %q", string(c))
	}
}

// aligns is the byte boundary the type starts on.
func (t *dtype) aligns() int {
	switch t.code {
	case 'y', 'g', 'v':
		return 1
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 'h', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	default:
		return 1
	}
}

// decoder reads values from a message, aligning as the specification says.
type decoder struct {
	b   []byte
	off int
}

func (d *decoder) align(n int) error {
	for d.off%n != 0 {
		if d.off >= len(d.b) {
			return errShort
		}
		d.off++
	}
	return nil
}

var errShort = errors.New("truncated D-Bus message")

func (d *decoder) take(n int) ([]byte, error) {
	if n < 0 || d.off+n > len(d.b) {
		return nil, errShort
	}
	out := d.b[d.off : d.off+n]
	d.off += n
	return out, nil
}

func (d *decoder) u8() (uint8, error) {
	b, err := d.take(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (d *decoder) u32() (uint32, error) {
	if err := d.align(4); err != nil {
		return 0, err
	}
	b, err := d.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (d *decoder) string() (string, error) {
	n, err := d.u32()
	if err != nil {
		return "", err
	}
	b, err := d.take(int(n) + 1)
	if err != nil {
		return "", err
	}
	return string(b[:n]), nil
}

func (d *decoder) signature() (string, error) {
	n, err := d.u8()
	if err != nil {
		return "", err
	}
	b, err := d.take(int(n) + 1)
	if err != nil {
		return "", err
	}
	return string(b[:n]), nil
}

// decode reads one value of the type.
func (d *decoder) decode(t *dtype) (any, error) {
	switch t.code {
	case 'y':
		return d.u8()
	case 'b':
		v, err := d.u32()
		return v != 0, err
	case 'n':
		if err := d.align(2); err != nil {
			return nil, err
		}
		b, err := d.take(2)
		if err != nil {
			return nil, err
		}
		return int16(binary.LittleEndian.Uint16(b)), nil
	case 'q':
		if err := d.align(2); err != nil {
			return nil, err
		}
		b, err := d.take(2)
		if err != nil {
			return nil, err
		}
		return binary.LittleEndian.Uint16(b), nil
	case 'i':
		if err := d.align(4); err != nil {
			return nil, err
		}
		b, err := d.take(4)
		if err != nil {
			return nil, err
		}
		return int32(binary.LittleEndian.Uint32(b)), nil
	case 'u', 'h':
		return d.u32()
	case 'x':
		if err := d.align(8); err != nil {
			return nil, err
		}
		b, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return int64(binary.LittleEndian.Uint64(b)), nil
	case 't':
		if err := d.align(8); err != nil {
			return nil, err
		}
		b, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return binary.LittleEndian.Uint64(b), nil
	case 'd':
		if err := d.align(8); err != nil {
			return nil, err
		}
		b, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(b)), nil
	case 's', 'o':
		return d.string()
	case 'g':
		return d.signature()
	case 'v':
		sig, err := d.signature()
		if err != nil {
			return nil, err
		}
		types, err := parseTypes(sig)
		if err != nil {
			return nil, err
		}
		if len(types) != 1 {
			return nil, fmt.Errorf("variant signature %q must hold one type", sig)
		}
		return d.decode(types[0])
	case 'a':
		n, err := d.u32()
		if err != nil {
			return nil, err
		}
		if err := d.align(t.elem.aligns()); err != nil {
			return nil, err
		}
		end := d.off + int(n)
		if end > len(d.b) {
			return nil, errShort
		}
		if t.elem.code == 'y' {
			return d.take(int(n))
		}
		if t.elem.code == '{' && t.elem.fields[0].code == 's' {
			out := make(map[string]any)
			for d.off < end {
				// Dict entries are 8-aligned structures.
				if err := d.align(8); err != nil {
					return nil, err
				}
				key, err := d.decode(t.elem.fields[0])
				if err != nil {
					return nil, err
				}
				value, err := d.decode(t.elem.fields[1])
				if err != nil {
					return nil, err
				}
				out[key.(string)] = value
			}
			return out, nil
		}
		out := make([]any, 0, 4)
		for d.off < end {
			value, err := d.decode(t.elem)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	case '(':
		if err := d.align(8); err != nil {
			return nil, err
		}
		out := make([]any, 0, len(t.fields))
		for _, f := range t.fields {
			value, err := d.decode(f)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	case '{':
		if err := d.align(8); err != nil {
			return nil, err
		}
		key, err := d.decode(t.fields[0])
		if err != nil {
			return nil, err
		}
		value, err := d.decode(t.fields[1])
		if err != nil {
			return nil, err
		}
		return []any{key, value}, nil
	default:
		return nil, fmt.Errorf("cannot decode type %q", string(t.code))
	}
}

// encodeBody encodes the values as the body of a message whose body starts
// at the byte offset base.
func encodeBody(base int, sig string, values []any) ([]byte, error) {
	types, err := parseTypes(sig)
	if err != nil {
		return nil, err
	}
	if len(types) != len(values) {
		return nil, fmt.Errorf("signature %q takes %d values, got %d", sig, len(types), len(values))
	}
	e := &encoder{base: base}
	for i, t := range types {
		if err := e.value(t, values[i]); err != nil {
			return nil, err
		}
	}
	return e.b, nil
}

// encoder writes values, aligning against the message's start.
type encoder struct {
	b    []byte
	base int
}

func (e *encoder) absolute() int { return e.base + len(e.b) }

func (e *encoder) pad(n int) {
	for e.absolute()%n != 0 {
		e.b = append(e.b, 0)
	}
}

func (e *encoder) value(t *dtype, v any) error {
	switch t.code {
	case 'y':
		b, ok := v.(uint8)
		if !ok {
			return fmt.Errorf("want uint8 for y, got %T", v)
		}
		e.b = append(e.b, b)
	case 'b':
		on, ok := v.(bool)
		if !ok {
			return fmt.Errorf("want bool for b, got %T", v)
		}
		e.pad(4)
		var n uint32
		if on {
			n = 1
		}
		e.b = binary.LittleEndian.AppendUint32(e.b, n)
	case 'n':
		n, ok := v.(int16)
		if !ok {
			return fmt.Errorf("want int16 for n, got %T", v)
		}
		e.pad(2)
		e.b = binary.LittleEndian.AppendUint16(e.b, uint16(n))
	case 'q':
		n, ok := v.(uint16)
		if !ok {
			return fmt.Errorf("want uint16 for q, got %T", v)
		}
		e.pad(2)
		e.b = binary.LittleEndian.AppendUint16(e.b, n)
	case 'i':
		n, ok := v.(int32)
		if !ok {
			return fmt.Errorf("want int32 for i, got %T", v)
		}
		e.pad(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, uint32(n))
	case 'u':
		n, ok := v.(uint32)
		if !ok {
			return fmt.Errorf("want uint32 for u, got %T", v)
		}
		e.pad(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, n)
	case 'h':
		n, ok := v.(uint32)
		if !ok {
			return fmt.Errorf("want unix fd for h, got %T", v)
		}
		e.pad(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, n)
	case 'x':
		n, ok := v.(int64)
		if !ok {
			return fmt.Errorf("want int64 for x, got %T", v)
		}
		e.pad(8)
		e.b = binary.LittleEndian.AppendUint64(e.b, uint64(n))
	case 't':
		n, ok := v.(uint64)
		if !ok {
			return fmt.Errorf("want uint64 for t, got %T", v)
		}
		e.pad(8)
		e.b = binary.LittleEndian.AppendUint64(e.b, n)
	case 'd':
		f, ok := v.(float64)
		if !ok {
			return fmt.Errorf("want float64 for d, got %T", v)
		}
		e.pad(8)
		e.b = binary.LittleEndian.AppendUint64(e.b, math.Float64bits(f))
	case 's', 'o':
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("want string for %c, got %T", t.code, v)
		}
		e.pad(4)
		e.b = binary.LittleEndian.AppendUint32(e.b, uint32(len(s)))
		e.b = append(e.b, s...)
		e.b = append(e.b, 0)
	case 'g':
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("want signature string, got %T", v)
		}
		if len(s) > 255 {
			return errors.New("signature too long")
		}
		e.b = append(e.b, byte(len(s)))
		e.b = append(e.b, s...)
		e.b = append(e.b, 0)
	case 'v':
		vr, ok := v.(Variant)
		if !ok {
			inferred, err := inferVariant(v)
			if err != nil {
				return err
			}
			vr = inferred
		}
		e.b = append(e.b, byte(len(vr.Sig)))
		e.b = append(e.b, vr.Sig...)
		e.b = append(e.b, 0)
		types, err := parseTypes(vr.Sig)
		if err != nil {
			return err
		}
		if len(types) != 1 {
			return errors.New("variant signature must hold one type")
		}
		return e.value(types[0], vr.Value)
	case 'a':
		values, err := arrayValues(v)
		if err != nil {
			return err
		}
		e.pad(4)
		lengthAt := len(e.b)
		e.b = binary.LittleEndian.AppendUint32(e.b, 0)
		e.pad(t.elem.aligns())
		start := e.absolute()
		for _, value := range values {
			if err := e.value(t.elem, value); err != nil {
				return err
			}
		}
		binary.LittleEndian.PutUint32(e.b[lengthAt:], uint32(e.absolute()-start))
	case '(':
		e.pad(8)
		fields, ok := v.([]any)
		if !ok || len(fields) != len(t.fields) {
			return fmt.Errorf("want %d struct fields, got %T", len(t.fields), v)
		}
		for i, f := range t.fields {
			if err := e.value(f, fields[i]); err != nil {
				return err
			}
		}
	case '{':
		e.pad(8)
		entry, ok := v.([]any)
		if !ok || len(entry) != 2 {
			return fmt.Errorf("want dict entry pair, got %T", v)
		}
		if err := e.value(t.fields[0], entry[0]); err != nil {
			return err
		}
		return e.value(t.fields[1], entry[1])
	default:
		return fmt.Errorf("cannot encode type %q", string(t.code))
	}
	return nil
}

// arrayValues turns the Go values this package accepts for an array into a
// slice of elements.
func arrayValues(v any) ([]any, error) {
	switch values := v.(type) {
	case []any:
		return values, nil
	case []byte:
		out := make([]any, len(values))
		for i, value := range values {
			out[i] = value
		}
		return out, nil
	case []string:
		out := make([]any, len(values))
		for i, value := range values {
			out[i] = value
		}
		return out, nil
	case map[string]any:
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := make([]any, 0, len(keys))
		for _, key := range keys {
			out = append(out, []any{key, values[key]})
		}
		return out, nil
	default:
		return nil, fmt.Errorf("want array, got %T", v)
	}
}

// inferVariant labels a Go value with the signature D-Bus sends it as,
// so dictionaries of variants can be built from plain Go maps.
func inferVariant(v any) (Variant, error) {
	switch value := v.(type) {
	case string:
		return Variant{Sig: "s", Value: value}, nil
	case bool:
		return Variant{Sig: "b", Value: value}, nil
	case uint8:
		return Variant{Sig: "y", Value: value}, nil
	case int16:
		return Variant{Sig: "n", Value: value}, nil
	case uint16:
		return Variant{Sig: "q", Value: value}, nil
	case int32:
		return Variant{Sig: "i", Value: value}, nil
	case uint32:
		return Variant{Sig: "u", Value: value}, nil
	case int64:
		return Variant{Sig: "x", Value: value}, nil
	case uint64:
		return Variant{Sig: "t", Value: value}, nil
	case float64:
		return Variant{Sig: "d", Value: value}, nil
	case []string:
		return Variant{Sig: "as", Value: value}, nil
	case []any:
		return Variant{Sig: "av", Value: value}, nil
	case map[string]any:
		return Variant{Sig: "a{sv}", Value: value}, nil
	default:
		return Variant{}, fmt.Errorf("cannot encode %T as a variant", v)
	}
}

// marshalMessage encodes a message.
func marshalMessage(m *Message) ([]byte, error) {
	fields := &encoder{base: 16}
	add := func(code byte, sig string, value any) error {
		fields.pad(8)
		if err := fields.value(&dtype{code: 'y'}, code); err != nil {
			return err
		}
		types, err := parseTypes(sig)
		if err != nil {
			return err
		}
		sigField := &encoder{base: fields.absolute()}
		if err := sigField.value(&dtype{code: 'g'}, sig); err != nil {
			return err
		}
		fields.b = append(fields.b, sigField.b...)
		return fields.value(types[0], value)
	}
	// Header fields go out in the order the specification numbers them.
	if m.path != "" {
		if err := add(fieldPath, "o", m.path); err != nil {
			return nil, err
		}
	}
	if m.iface != "" {
		if err := add(fieldInterface, "s", m.iface); err != nil {
			return nil, err
		}
	}
	if m.member != "" {
		if err := add(fieldMember, "s", m.member); err != nil {
			return nil, err
		}
	}
	if m.errorName != "" {
		if err := add(fieldErrorName, "s", m.errorName); err != nil {
			return nil, err
		}
	}
	if m.replySerial != 0 {
		if err := add(fieldReplySerial, "u", m.replySerial); err != nil {
			return nil, err
		}
	}
	if m.destination != "" {
		if err := add(fieldDestination, "s", m.destination); err != nil {
			return nil, err
		}
	}
	if m.sender != "" {
		if err := add(fieldSender, "s", m.sender); err != nil {
			return nil, err
		}
	}
	if m.sig != "" {
		if err := add(fieldSignature, "g", m.sig); err != nil {
			return nil, err
		}
	}

	out := make([]byte, 16)
	out[0] = 'l'
	out[1] = byte(m.typ)
	out[2] = m.flags
	out[3] = 1
	binary.LittleEndian.PutUint32(out[8:], m.serial)
	binary.LittleEndian.PutUint32(out[12:], uint32(len(fields.b)))
	out = append(out, fields.b...)
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	body, err := encodeBody(len(out), m.sig, m.body)
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(body)))
	out = append(out, body...)
	return out, nil
}

// unmarshalMessage decodes one message. It returns the message and the
// number of bytes it took.
func unmarshalMessage(b []byte) (*Message, int, error) {
	if len(b) < 16 {
		return nil, 0, errShort
	}
	if b[0] != 'l' {
		return nil, 0, fmt.Errorf("unsupported byte order %q", string(b[0]))
	}
	bodyLen := int(binary.LittleEndian.Uint32(b[4:]))
	serial := binary.LittleEndian.Uint32(b[8:])
	fieldsLen := int(binary.LittleEndian.Uint32(b[12:]))
	fieldsAt := 16
	bodyAt := alignUp(16+fieldsLen, 8)
	end := bodyAt + bodyLen
	if end > len(b) {
		return nil, 0, errShort
	}

	m := &Message{
		typ:    messageType(b[1]),
		flags:  b[2],
		serial: serial,
	}
	switch m.typ {
	case methodCall, methodReturn, errorReply, signalMsg:
	default:
		return nil, 0, fmt.Errorf("unknown message type %d", m.typ)
	}

	fieldsEnd := fieldsAt + fieldsLen
	d := &decoder{b: b[:bodyAt], off: fieldsAt}
	for d.off < fieldsEnd {
		if err := d.align(8); err != nil {
			return nil, 0, err
		}
		code, err := d.u8()
		if err != nil {
			return nil, 0, err
		}
		value, err := d.decode(&dtype{code: 'v'})
		if err != nil {
			return nil, 0, err
		}
		switch code {
		case fieldPath:
			m.path, _ = value.(string)
		case fieldInterface:
			m.iface, _ = value.(string)
		case fieldMember:
			m.member, _ = value.(string)
		case fieldErrorName:
			m.errorName, _ = value.(string)
		case fieldReplySerial:
			m.replySerial, _ = value.(uint32)
		case fieldDestination:
			m.destination, _ = value.(string)
		case fieldSender:
			m.sender, _ = value.(string)
		case fieldSignature:
			m.sig, _ = value.(string)
		}
	}

	dd := &decoder{b: b[:end], off: bodyAt}
	types, err := parseTypes(m.sig)
	if err != nil {
		return nil, 0, err
	}
	m.body = make([]any, 0, len(types))
	for _, t := range types {
		value, err := dd.decode(t)
		if err != nil {
			return nil, 0, err
		}
		m.body = append(m.body, value)
	}
	return m, end, nil
}

func alignUp(n, a int) int {
	if n%a == 0 {
		return n
	}
	return n + a - n%a
}

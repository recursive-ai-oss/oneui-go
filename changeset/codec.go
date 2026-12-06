package changeset

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"
)

// DecodeError describes malformed encoded input. It wraps [ErrMalformed].
type DecodeError struct {
	Offset int // byte offset of the problem, or -1 when unknown
	Msg    string
}

// Error implements error.
func (e *DecodeError) Error() string {
	if e.Offset < 0 {
		return "changeset: malformed input: " + e.Msg
	}
	return fmt.Sprintf("changeset: malformed input at byte %d: %s", e.Offset, e.Msg)
}

// Unwrap returns [ErrMalformed].
func (e *DecodeError) Unwrap() error { return ErrMalformed }

// ---- JSON ----------------------------------------------------------------

// AppendJSON appends the JSON encoding of cs to dst:
//
//	{"version":3,"sequence":1,"changes":[{"kind":"SetText","node":4,"value":"hi"}]}
//
// Zero ids are omitted. Name and Value are written when the kind uses them
// (so SetText with an empty Value writes "value":""), and for the scroll kinds
// only when non-empty. The output is deterministic.
func (cs ChangeSet) AppendJSON(dst []byte) []byte {
	dst = append(dst, `{"version":`...)
	dst = strconv.AppendInt(dst, int64(cs.Version), 10)
	dst = append(dst, `,"sequence":`...)
	dst = strconv.AppendUint(dst, cs.Sequence, 10)
	dst = append(dst, `,"changes":[`...)
	for i := range cs.Changes {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = cs.Changes[i].AppendJSON(dst)
	}
	return append(dst, ']', '}')
}

// MarshalJSON implements json.Marshaler with [ChangeSet.AppendJSON].
func (cs ChangeSet) MarshalJSON() ([]byte, error) { return cs.AppendJSON(nil), nil }

// UnmarshalJSON implements json.Unmarshaler with the default [Limits].
func (cs *ChangeSet) UnmarshalJSON(data []byte) error {
	v, err := DecodeJSON(data, Limits{})
	if err != nil {
		return err
	}
	*cs = v
	return nil
}

// AppendJSON appends the JSON object for c (see [ChangeSet.AppendJSON]).
func (c Change) AppendJSON(dst []byte) []byte {
	dst = append(dst, `{"kind":`...)
	dst = appendJSONString(dst, c.Kind.String())
	f := uint8(0)
	if c.Kind < kindCount {
		f = kindFields[c.Kind]
	}
	if c.Node != 0 && f&fNode != 0 {
		dst = append(dst, `,"node":`...)
		dst = strconv.AppendUint(dst, uint64(c.Node), 10)
	}
	if c.Other != 0 && f&fOther != 0 {
		dst = append(dst, `,"other":`...)
		dst = strconv.AppendUint(dst, uint64(c.Other), 10)
	}
	if c.Before != 0 && f&fBefore != 0 {
		dst = append(dst, `,"before":`...)
		dst = strconv.AppendUint(dst, uint64(c.Before), 10)
	}
	scroll := c.Kind >= ScrollIntoView && c.Kind < kindCount
	if f&fName != 0 && (c.Name != "" || !scroll) {
		dst = append(dst, `,"name":`...)
		dst = appendJSONString(dst, c.Name)
	}
	if f&fValue != 0 && (c.Value != "" || !scroll) {
		dst = append(dst, `,"value":`...)
		dst = appendJSONString(dst, c.Value)
	}
	if c.Kind == SetProperty && c.ValueKind != ValueNone {
		dst = append(dst, `,"valueKind":`...)
		dst = appendJSONString(dst, c.ValueKind.String())
		if c.ValueKind == ValueNumber {
			dst = append(dst, `,"number":`...)
			dst = appendJSONNumber(dst, c.Number)
		}
	}
	return append(dst, '}')
}

// appendJSONNumber writes f as a JSON number; JSON has no NaN or infinities,
// so those are written as the strings "NaN", "Infinity" and "-Infinity".
func appendJSONNumber(dst []byte, f float64) []byte {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return appendJSONString(dst, FormatNumber(f))
	}
	return append(dst, FormatNumber(f)...)
}

const hexDigits = "0123456789abcdef"

func appendJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b >= 0x20 && b != '"' && b != '\\' {
				i++
				continue
			}
			dst = append(dst, s[start:i]...)
			switch b {
			case '"', '\\':
				dst = append(dst, '\\', b)
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[b>>4], hexDigits[b&0xf])
			}
			i++
			start = i
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			dst = append(dst, s[start:i]...)
			dst = append(dst, `\ufffd`...)
			i += n
			start = i
			continue
		}
		i += n
	}
	dst = append(dst, s[start:]...)
	return append(dst, '"')
}

type jsonChange struct {
	Kind   *string `json:"kind"`
	Node   uint32  `json:"node"`
	Other  uint32  `json:"other"`
	Before uint32  `json:"before"`
	Name   *string `json:"name"`
	Value  *string `json:"value"`

	ValueKind *string         `json:"valueKind"`
	Number    json.RawMessage `json:"number"`
}

type jsonSet struct {
	Version  *int         `json:"version"`
	Sequence uint64       `json:"sequence"`
	Changes  []jsonChange `json:"changes"`
}

// DecodeJSON decodes the JSON encoding of a change set. The input must be one
// JSON object with only the documented fields; kinds must be known and
// available in the set's version. Limits bound size, count and string length.
// Errors wrap [ErrMalformed].
func DecodeJSON(data []byte, lim Limits) (ChangeSet, error) {
	lim = lim.orDefault()
	if len(data) > lim.MaxBytes {
		return ChangeSet{}, &DecodeError{-1, "input larger than the limit"}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var js jsonSet
	if err := dec.Decode(&js); err != nil {
		return ChangeSet{}, &DecodeError{-1, err.Error()}
	}
	if dec.More() {
		return ChangeSet{}, &DecodeError{int(dec.InputOffset()), "data after the change set"}
	}
	if js.Version == nil {
		return ChangeSet{}, &DecodeError{-1, "missing version"}
	}
	if err := checkVersion(*js.Version); err != nil {
		return ChangeSet{}, err
	}
	if len(js.Changes) > lim.MaxChanges {
		return ChangeSet{}, &DecodeError{-1, "more changes than the limit"}
	}
	cs := ChangeSet{Version: *js.Version, Sequence: js.Sequence, Changes: make([]Change, len(js.Changes))}
	for i, jc := range js.Changes {
		if jc.Kind == nil {
			return ChangeSet{}, &DecodeError{-1, fmt.Sprintf("change %d: missing kind", i)}
		}
		k, ok := ParseKind(*jc.Kind)
		if !ok {
			return ChangeSet{}, &DecodeError{-1, fmt.Sprintf("change %d: unknown kind %q", i, truncate(*jc.Kind))}
		}
		if k.MinVersion() > cs.Version {
			return ChangeSet{}, &DecodeError{-1, fmt.Sprintf("change %d: %s needs version %d", i, k, k.MinVersion())}
		}
		c := Change{Kind: k, Node: NodeID(jc.Node), Other: NodeID(jc.Other), Before: NodeID(jc.Before)}
		if jc.Name != nil {
			if len(*jc.Name) > lim.MaxString {
				return ChangeSet{}, &DecodeError{-1, fmt.Sprintf("change %d: name longer than the limit", i)}
			}
			c.Name = *jc.Name
		}
		if jc.Value != nil {
			if len(*jc.Value) > lim.MaxString {
				return ChangeSet{}, &DecodeError{-1, fmt.Sprintf("change %d: value longer than the limit", i)}
			}
			c.Value = *jc.Value
		}
		if jc.ValueKind != nil || jc.Number != nil {
			if err := jsonTyped(&c, &jc, cs.Version, i); err != nil {
				return ChangeSet{}, err
			}
		}
		cs.Changes[i] = c.normalized()
	}
	return cs, nil
}

// jsonTyped reads the version 4 fields of a SetProperty.
func jsonTyped(c *Change, jc *jsonChange, version, i int) error {
	if c.Kind != SetProperty {
		return &DecodeError{-1, fmt.Sprintf("change %d: valueKind and number belong to SetProperty", i)}
	}
	if version < VersionTyped {
		return &DecodeError{-1, fmt.Sprintf("change %d: valueKind needs version %d", i, VersionTyped)}
	}
	kind := ValueNone
	if jc.ValueKind != nil {
		k, ok := ParseValueKind(*jc.ValueKind)
		if !ok {
			return &DecodeError{-1, fmt.Sprintf("change %d: unknown valueKind %q", i, truncate(*jc.ValueKind))}
		}
		kind = k
	}
	c.ValueKind = kind
	if jc.Number != nil {
		if kind != ValueNumber {
			return &DecodeError{-1, fmt.Sprintf("change %d: number needs valueKind Number", i)}
		}
		f, err := parseJSONNumber(jc.Number)
		if err != nil {
			return &DecodeError{-1, fmt.Sprintf("change %d: %v", i, err)}
		}
		c.Number = f
	}
	return nil
}

// ParseValueKind is the inverse of [ValueKind.String].
func ParseValueKind(s string) (ValueKind, bool) {
	for i, n := range valueKindNames {
		if n == s {
			return ValueKind(i), true
		}
	}
	return 0, false
}

func parseJSONNumber(raw json.RawMessage) (float64, error) {
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, fmt.Errorf("number is not a number")
		}
		switch s {
		case "NaN":
			return math.NaN(), nil
		case "Infinity":
			return math.Inf(1), nil
		case "-Infinity":
			return math.Inf(-1), nil
		}
		return 0, fmt.Errorf("number is not a number")
	}
	f, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.IsInf(f, 0) {
		return 0, fmt.Errorf("number is not a finite number")
	}
	return f, nil
}

func truncate(s string) string {
	if len(s) > 32 {
		return s[:32] + "..."
	}
	return s
}

func checkVersion(v int) error {
	if v < 1 || v > MaxVersion {
		return &DecodeError{-1, fmt.Sprintf("version %d is not 1 to %d", v, MaxVersion)}
	}
	return nil
}

// ---- binary --------------------------------------------------------------

// AppendBinary appends the compact binary encoding of cs to dst: uvarint
// version, sequence and change count, then per change one kind byte followed
// by the fields the kind uses (uvarint ids; strings as uvarint length and
// bytes). In a set of version 4 a SetProperty ends with its value kind (one
// byte) and, for a number, the eight bytes of its bits, little endian. The
// output is deterministic.
func (cs ChangeSet) AppendBinary(dst []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64(cs.Version))
	dst = binary.AppendUvarint(dst, cs.Sequence)
	dst = binary.AppendUvarint(dst, uint64(len(cs.Changes)))
	for i := range cs.Changes {
		c := &cs.Changes[i]
		dst = append(dst, byte(c.Kind))
		f := uint8(0)
		if c.Kind < kindCount {
			f = kindFields[c.Kind]
		}
		if f&fNode != 0 {
			dst = binary.AppendUvarint(dst, uint64(c.Node))
		}
		if f&fOther != 0 {
			dst = binary.AppendUvarint(dst, uint64(c.Other))
		}
		if f&fBefore != 0 {
			dst = binary.AppendUvarint(dst, uint64(c.Before))
		}
		if f&fName != 0 {
			dst = binary.AppendUvarint(dst, uint64(len(c.Name)))
			dst = append(dst, c.Name...)
		}
		if f&fValue != 0 {
			dst = binary.AppendUvarint(dst, uint64(len(c.Value)))
			dst = append(dst, c.Value...)
		}
		if c.Kind == SetProperty && cs.Version >= VersionTyped {
			// Version 4 appends the value's type, and a number's eight bytes.
			dst = append(dst, byte(c.ValueKind))
			if c.ValueKind == ValueNumber {
				dst = binary.LittleEndian.AppendUint64(dst, math.Float64bits(c.Number))
			}
		}
	}
	return dst
}

type reader struct {
	b   []byte
	off int
}

func (r *reader) uvarint() (uint64, error) {
	v, n := binary.Uvarint(r.b[r.off:])
	if n <= 0 {
		return 0, &DecodeError{r.off, "bad varint"}
	}
	r.off += n
	return v, nil
}

func (r *reader) id() (NodeID, error) {
	at := r.off
	v, err := r.uvarint()
	if err != nil {
		return 0, err
	}
	if v > math.MaxUint32 {
		return 0, &DecodeError{at, "node id out of range"}
	}
	return NodeID(v), nil
}

func (r *reader) str(max int) (string, error) {
	at := r.off
	n, err := r.uvarint()
	if err != nil {
		return "", err
	}
	if n > uint64(max) || n > uint64(len(r.b)-r.off) {
		return "", &DecodeError{at, "string longer than the input or the limit"}
	}
	s := string(r.b[r.off : r.off+int(n)])
	r.off += int(n)
	return s, nil
}

// typed reads the version 4 tail of a SetProperty: the value kind and, for a
// number, its eight bytes.
func (r *reader) typed(c *Change) error {
	if r.off >= len(r.b) {
		return &DecodeError{r.off, "truncated"}
	}
	k := ValueKind(r.b[r.off])
	if !k.Valid() {
		return &DecodeError{r.off, "unknown value kind"}
	}
	r.off++
	c.ValueKind = k
	if k == ValueNumber {
		if len(r.b)-r.off < 8 {
			return &DecodeError{r.off, "truncated"}
		}
		c.Number = math.Float64frombits(binary.LittleEndian.Uint64(r.b[r.off:]))
		r.off += 8
	}
	c.Kind = SetProperty
	*c = c.normalized()
	return nil
}

// DecodeBinary decodes the encoding of [ChangeSet.AppendBinary]. The whole
// input must be consumed. Strings are copied, so data may be reused.
// Errors are *[DecodeError] and wrap [ErrMalformed].
func DecodeBinary(data []byte, lim Limits) (ChangeSet, error) {
	lim = lim.orDefault()
	if len(data) > lim.MaxBytes {
		return ChangeSet{}, &DecodeError{-1, "input larger than the limit"}
	}
	r := &reader{b: data}
	ver, err := r.uvarint()
	if err != nil {
		return ChangeSet{}, err
	}
	if ver < 1 || ver > MaxVersion {
		return ChangeSet{}, &DecodeError{0, fmt.Sprintf("version %d is not 1 to %d", ver, MaxVersion)}
	}
	seq, err := r.uvarint()
	if err != nil {
		return ChangeSet{}, err
	}
	at := r.off
	n, err := r.uvarint()
	if err != nil {
		return ChangeSet{}, err
	}
	// Every change takes at least one byte, so a count beyond the remaining
	// input is a lie that must not drive an allocation.
	if n > uint64(lim.MaxChanges) || n > uint64(len(data)-r.off) {
		return ChangeSet{}, &DecodeError{at, "change count beyond the input or the limit"}
	}
	cs := ChangeSet{Version: int(ver), Sequence: seq, Changes: make([]Change, 0, n)}
	for i := uint64(0); i < n; i++ {
		if r.off >= len(data) {
			return ChangeSet{}, &DecodeError{r.off, "truncated"}
		}
		kat := r.off
		k := Kind(data[r.off])
		r.off++
		if !k.Valid() {
			return ChangeSet{}, &DecodeError{kat, "unknown kind"}
		}
		if k.MinVersion() > cs.Version {
			return ChangeSet{}, &DecodeError{kat, k.String() + " is newer than the set's version"}
		}
		c := Change{Kind: k}
		f := kindFields[k]
		if f&fNode != 0 {
			if c.Node, err = r.id(); err != nil {
				return ChangeSet{}, err
			}
		}
		if f&fOther != 0 {
			if c.Other, err = r.id(); err != nil {
				return ChangeSet{}, err
			}
		}
		if f&fBefore != 0 {
			if c.Before, err = r.id(); err != nil {
				return ChangeSet{}, err
			}
		}
		if f&fName != 0 {
			if c.Name, err = r.str(lim.MaxString); err != nil {
				return ChangeSet{}, err
			}
		}
		if f&fValue != 0 {
			if c.Value, err = r.str(lim.MaxString); err != nil {
				return ChangeSet{}, err
			}
		}
		if k == SetProperty && cs.Version >= VersionTyped {
			if err := r.typed(&c); err != nil {
				return ChangeSet{}, err
			}
		}
		cs.Changes = append(cs.Changes, c)
	}
	if r.off != len(data) {
		return ChangeSet{}, &DecodeError{r.off, "data after the change set"}
	}
	return cs, nil
}

// normalized zeroes the fields the kind does not use, so a decoded change
// re-encodes to the same bytes.
func (c Change) normalized() Change {
	f := kindFields[c.Kind]
	if f&fNode == 0 {
		c.Node = 0
	}
	if f&fOther == 0 {
		c.Other = 0
	}
	if f&fBefore == 0 {
		c.Before = 0
	}
	if f&fName == 0 {
		c.Name = ""
	}
	if f&fValue == 0 {
		c.Value = ""
	}
	if c.Kind != SetProperty {
		c.ValueKind, c.Number = ValueNone, 0
	} else if c.ValueKind != ValueNumber {
		c.Number = 0
	}
	if c.Kind == SetProperty && c.ValueKind == ValueNull {
		c.Value = ""
	}
	return c
}

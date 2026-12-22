package changeset

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func sample() ChangeSet {
	return ChangeSet{Version: 3, Sequence: 7, Changes: []Change{
		{Kind: CreateElement, Node: 2, Name: "div"},
		{Kind: CreateText, Node: 3, Value: ""},
		{Kind: CreateElementNS, Node: 4, Name: "linearGradient", Value: SVGNamespace},
		{Kind: Insert, Node: 2, Other: 3},
		{Kind: Insert, Node: 1, Other: 2, Before: 0},
		{Kind: Move, Node: 1, Other: 2, Before: 9},
		{Kind: SetAttribute, Node: 2, Name: "title", Value: "a \"q\" <b> \n\t\u2028 é \x01"},
		{Kind: SetText, Node: 3, Value: ""},
		{Kind: SetStyle, Node: 2, Name: "--x", Value: "1px"},
		{Kind: AddStyleSheet, Name: "k", Value: "p{}"},
		{Kind: Focus, Node: 2},
		{Kind: ScrollTo, Node: 2, Name: "3.5", Value: "", Other: NodeID(BehaviorSmooth)},
		{Kind: ScrollIntoView, Node: 2, Name: "start", Value: "nearest"},
		{Kind: Remove, Node: 2},
	}}
}

func TestJSONShape(t *testing.T) {
	cs := ChangeSet{Version: 3, Sequence: 1, Changes: []Change{
		{Kind: CreateElement, Node: 2, Name: "p"},
		{Kind: SetText, Node: 3, Value: ""},
		{Kind: Insert, Node: 1, Other: 2},
		{Kind: ScrollTo, Node: 2, Name: "3.5", Other: 2},
	}}
	got := string(cs.AppendJSON(nil))
	want := `{"version":3,"sequence":1,"changes":[{"kind":"CreateElement","node":2,"name":"p"},` +
		`{"kind":"SetText","node":3,"value":""},{"kind":"Insert","node":1,"other":2},` +
		`{"kind":"ScrollTo","node":2,"other":2,"name":"3.5"}]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRoundTrips(t *testing.T) {
	cs := sample()
	// JSON: unused fields are dropped, so compare after a normalising pass.
	js := cs.AppendJSON(nil)
	back, err := DecodeJSON(js, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if again := back.AppendJSON(nil); !bytes.Equal(again, js) {
		t.Fatalf("JSON not stable:\n%s\n%s", js, again)
	}
	if back.Version != 3 || back.Sequence != 7 || len(back.Changes) != len(cs.Changes) {
		t.Fatalf("header: %+v", back)
	}
	// std encoding/json goes through the same methods.
	// (encoding/json re-escapes <, > and U+2028 in what MarshalJSON returns, so compare decoded sets.)
	viaStd, err := json.Marshal(cs)
	if err != nil {
		t.Fatal(err)
	}
	var viaUn ChangeSet
	if err := json.Unmarshal(viaStd, &viaUn); err != nil || !reflect.DeepEqual(viaUn, back) {
		t.Fatalf("json.Marshal then Unmarshal: %v", err)
	}
	// Binary is exact for the fields a kind uses (and the string with a bad byte survives).
	bin := cs.AppendBinary(nil)
	bb, err := DecodeBinary(bin, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bb, cs) {
		t.Fatalf("binary round trip:\n%+v\n%+v", bb, cs)
	}
	if len(bin) >= len(js) {
		t.Errorf("binary (%d bytes) is not smaller than JSON (%d)", len(bin), len(js))
	}
}

func TestKindTable(t *testing.T) {
	// The numeric values are part of the binary encoding.
	for k, want := range map[Kind]uint8{CreateElement: 0, AddStyleSheet: 15, CreateElementNS: 16, Focus: 17, ScrollIntoView: 18, ScrollTo: 19, ScrollBy: 20} {
		if uint8(k) != want {
			t.Errorf("%s = %d, want %d", k, k, want)
		}
	}
	for k := Kind(0); k < kindCount; k++ {
		if back, ok := ParseKind(k.String()); !ok || back != k {
			t.Errorf("ParseKind(%q) = %v %v", k.String(), back, ok)
		}
	}
	if Kind(99).Valid() || Kind(99).String() != "Kind(99)" {
		t.Error("kind 99")
	}
}

func TestDecodeRejects(t *testing.T) {
	bad := map[string]string{
		"not json":         `nope`,
		"two objects":      `{"version":3,"sequence":1,"changes":[]}{}`,
		"no version":       `{"sequence":1,"changes":[]}`,
		"version 7":        `{"version":7,"sequence":1,"changes":[]}`,
		"v6 kind in v5":    `{"version":5,"sequence":1,"changes":[{"kind":"ShowModal","node":2}]}`,
		"version 0":        `{"version":0,"sequence":1,"changes":[]}`,
		"unknown kind":     `{"version":3,"sequence":1,"changes":[{"kind":"Explode"}]}`,
		"no kind":          `{"version":3,"sequence":1,"changes":[{"node":2}]}`,
		"unknown field":    `{"version":3,"sequence":1,"changes":[{"kind":"Focus","node":2,"extra":1}]}`,
		"v3 kind in v2":    `{"version":2,"sequence":1,"changes":[{"kind":"ScrollBy","node":2}]}`,
		"v2 kind in v1":    `{"version":1,"sequence":1,"changes":[{"kind":"Focus","node":2}]}`,
		"id overflow":      `{"version":3,"sequence":1,"changes":[{"kind":"Focus","node":4294967296}]}`,
		"negative id":      `{"version":3,"sequence":1,"changes":[{"kind":"Focus","node":-1}]}`,
		"window in v4":     `{"version":4,"sequence":1,"changes":[{"kind":"AddListener","node":-1,"name":"resize"}]}`,
		"node below -2":    `{"version":5,"sequence":1,"changes":[{"kind":"AddListener","node":-3,"name":"resize"}]}`,
		"wrong field type": `{"version":3,"sequence":1,"changes":[{"kind":"SetText","node":2,"value":5}]}`,
	}
	for name, in := range bad {
		_, err := DecodeJSON([]byte(in), Limits{})
		if !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: err = %v, want ErrMalformed", name, err)
		}
		var de *DecodeError
		if !errors.As(err, &de) {
			t.Errorf("%s: not a *DecodeError", name)
		}
	}
	if _, err := DecodeJSON([]byte(`{"version":1,"sequence":1,"changes":[{"kind":"Focus"`), Limits{}); !errors.Is(err, ErrMalformed) {
		t.Errorf("truncated: %v", err)
	}
}

func TestLimits(t *testing.T) {
	cs := ChangeSet{Version: 3, Sequence: 1, Changes: []Change{{Kind: SetText, Node: 2, Value: strings.Repeat("x", 100)}}}
	for name, enc := range map[string]func() error{
		"json":   func() error { _, err := DecodeJSON(cs.AppendJSON(nil), Limits{MaxString: 50}); return err },
		"binary": func() error { _, err := DecodeBinary(cs.AppendBinary(nil), Limits{MaxString: 50}); return err },
	} {
		if err := enc(); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s string limit: %v", name, err)
		}
	}
	if _, err := DecodeBinary(cs.AppendBinary(nil), Limits{MaxBytes: 10}); !errors.Is(err, ErrMalformed) {
		t.Errorf("size limit: %v", err)
	}
	two := ChangeSet{Version: 3, Sequence: 1, Changes: []Change{{Kind: Focus, Node: 2}, {Kind: Focus, Node: 3}}}
	if _, err := DecodeBinary(two.AppendBinary(nil), Limits{MaxChanges: 1}); !errors.Is(err, ErrMalformed) {
		t.Errorf("count limit: %v", err)
	}
	if _, err := DecodeJSON(two.AppendJSON(nil), Limits{MaxChanges: 1}); !errors.Is(err, ErrMalformed) {
		t.Errorf("json count limit: %v", err)
	}
}

// A count that claims a billion changes in a dozen bytes must not allocate for them.
func TestBinaryLyingCount(t *testing.T) {
	in := []byte{3, 1, 0xff, 0xff, 0xff, 0xff, 0x0f, 0, 0}
	allocs := testing.AllocsPerRun(10, func() {
		if _, err := DecodeBinary(in, Limits{MaxChanges: 1 << 30}); !errors.Is(err, ErrMalformed) {
			t.Fatalf("err = %v", err)
		}
	})
	if allocs > 5 {
		t.Fatalf("%v allocations for a lying count", allocs)
	}
}

func TestBinaryRejects(t *testing.T) {
	good := sample().AppendBinary(nil)
	for i := 0; i < len(good); i++ {
		if _, err := DecodeBinary(good[:i], Limits{}); !errors.Is(err, ErrMalformed) {
			t.Fatalf("a %d-byte prefix of %d decoded: %v", i, len(good), err)
		}
	}
	if _, err := DecodeBinary(append(append([]byte{}, good...), 0), Limits{}); !errors.Is(err, ErrMalformed) {
		t.Error("trailing byte accepted")
	}
	if _, err := DecodeBinary([]byte{9, 1, 0}, Limits{}); !errors.Is(err, ErrMalformed) {
		t.Error("version 9 accepted")
	}
	if _, err := DecodeBinary([]byte{3, 1, 1, 200}, Limits{}); !errors.Is(err, ErrMalformed) {
		t.Error("kind 200 accepted")
	}
}

func TestErrorUnwrap(t *testing.T) {
	e := &Error{Sequence: 3, Index: 2, Kind: Insert, Msg: "boom"}
	if !errors.Is(e, ErrChangeSet) || !strings.Contains(e.Error(), "Insert") {
		t.Fatal(e)
	}
}

func TestEventDefaults(t *testing.T) {
	var e Event
	e.Type = "focus"
	if e.Bubbles() {
		t.Error("focus bubbles")
	}
	e.Type = "focusin"
	if !e.Bubbles() {
		t.Error("focusin does not bubble")
	}
	e.StopPropagation()
	e.PreventDefault()
	if !e.PropagationStopped() || !e.DefaultPrevented() {
		t.Error("flags")
	}
}

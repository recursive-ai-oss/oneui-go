package changeset

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func typedSet() ChangeSet {
	return ChangeSet{Version: VersionTyped, Sequence: 2, Changes: []Change{
		NewCreateElement(2, "x-player"),
		NewSetPropertyText(2, "src", "a.mp4"),
		NewSetPropertyBool(2, "muted", true),
		NewSetPropertyNumber(2, "ratio", 0.5),
		NewSetPropertyNumber(2, "volume", 3),
		NewSetPropertyNull(2, "poster"),
		{Kind: SetProperty, Node: 2, Name: "value", Value: "plain"},
	}}
}

func TestTypedRoundTrip(t *testing.T) {
	cs := typedSet()
	for name, back := range map[string]func() (ChangeSet, error){
		"binary": func() (ChangeSet, error) { return DecodeBinary(cs.AppendBinary(nil), Limits{}) },
		"json":   func() (ChangeSet, error) { return DecodeJSON(cs.AppendJSON(nil), Limits{}) },
	} {
		got, err := back()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.Version != VersionTyped || len(got.Changes) != len(cs.Changes) {
			t.Fatalf("%s: %+v", name, got)
		}
		for i := range cs.Changes {
			if got.Changes[i] != cs.Changes[i] {
				t.Errorf("%s: change %d = %+v, want %+v", name, i, got.Changes[i], cs.Changes[i])
			}
		}
	}
}

func TestTypedJSONShape(t *testing.T) {
	c := NewSetPropertyNumber(4, "ratio", 0.5)
	want := `{"kind":"SetProperty","node":4,"name":"ratio","value":"0.5","valueKind":"Number","number":0.5}`
	if got := string(c.AppendJSON(nil)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// A change with no value kind is written as before.
	old := Change{Kind: SetProperty, Node: 4, Name: "value", Value: "x"}
	if got, want := string(old.AppendJSON(nil)), `{"kind":"SetProperty","node":4,"name":"value","value":"x"}`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

// A set of version 3 or lower encodes a SetProperty exactly as before, whatever its fields hold.
func TestOldVersionsKeepTheirEncoding(t *testing.T) {
	c := Change{Kind: SetProperty, Node: 2, Name: "value", Value: "x"}
	v3 := ChangeSet{Version: 3, Sequence: 1, Changes: []Change{c}}
	want := []byte{3, 1, 1, byte(SetProperty), 2, 5, 'v', 'a', 'l', 'u', 'e', 1, 'x'}
	if got := v3.AppendBinary(nil); string(got) != string(want) {
		t.Errorf("version 3 bytes %v, want %v", got, want)
	}
	typed := c
	typed.ValueKind = ValueText
	v3.Changes[0] = typed
	if got := v3.AppendBinary(nil); string(got) != string(want) {
		t.Errorf("a version 3 set must not carry the kind: %v", got)
	}
}

func TestNonFiniteNumbers(t *testing.T) {
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		cs := ChangeSet{Version: VersionTyped, Sequence: 1, Changes: []Change{NewSetPropertyNumber(2, "n", f)}}
		for _, enc := range []string{"binary", "json"} {
			var got ChangeSet
			var err error
			if enc == "binary" {
				got, err = DecodeBinary(cs.AppendBinary(nil), Limits{})
			} else {
				got, err = DecodeJSON(cs.AppendJSON(nil), Limits{})
			}
			if err != nil {
				t.Fatalf("%s %v: %v", enc, f, err)
			}
			g := got.Changes[0].Number
			if !(math.IsNaN(f) && math.IsNaN(g)) && g != f {
				t.Errorf("%s: %v came back %v", enc, f, g)
			}
			if got.Changes[0].Value != FormatNumber(f) {
				t.Errorf("%s: value %q", enc, got.Changes[0].Value)
			}
		}
	}
}

func TestFormatNumber(t *testing.T) {
	for in, want := range map[float64]string{
		0: "0", 5: "5", -2: "-2", 0.5: "0.5", 2.5: "2.5", 1234567: "1234567", 1e21: "1e+21", 1e-7: "1e-07",
		0.000001: "0.000001", 9007199254740992: "9007199254740992", math.Copysign(0, -1): "0",
	} {
		if got := FormatNumber(in); got != want {
			t.Errorf("FormatNumber(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestTypedRejects(t *testing.T) {
	bad := map[string]string{
		"kind in v3":        `{"version":3,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a","valueKind":"Text"}]}`,
		"unknown kind":      `{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a","valueKind":"Date"}]}`,
		"kind on SetText":   `{"version":4,"sequence":1,"changes":[{"kind":"SetText","node":2,"valueKind":"Text"}]}`,
		"number on text":    `{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a","valueKind":"Text","number":1}]}`,
		"number not number": `{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a","valueKind":"Number","number":"many"}]}`,
		"number object":     `{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a","valueKind":"Number","number":{}}]}`,
	}
	for name, in := range bad {
		if _, err := DecodeJSON([]byte(in), Limits{}); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	good := typedSet().AppendBinary(nil)
	for i := 0; i < len(good); i++ {
		if _, err := DecodeBinary(good[:i], Limits{}); !errors.Is(err, ErrMalformed) {
			t.Fatalf("a %d-byte prefix of %d decoded: %v", i, len(good), err)
		}
	}
	// An unknown value kind byte.
	one := ChangeSet{Version: VersionTyped, Sequence: 1, Changes: []Change{NewSetPropertyText(2, "a", "")}}.AppendBinary(nil)
	one[len(one)-1] = 9
	if _, err := DecodeBinary(one, Limits{}); !errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), "value kind") {
		t.Errorf("value kind 9: %v", err)
	}
}

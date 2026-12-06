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

// Both encoders leave the typed members out of a set below version 4, so one
// set means one thing in both encodings, and Check and MarshalJSON say so.
func TestTypedInOldSetEncodersAgree(t *testing.T) {
	cs := ChangeSet{Version: 3, Sequence: 1, Changes: []Change{NewSetPropertyNumber(2, "n", 3)}}
	if got := string(cs.AppendJSON(nil)); strings.Contains(got, "valueKind") || strings.Contains(got, "number") {
		t.Errorf("version 3 JSON carries typed members: %s", got)
	}
	if _, err := DecodeJSON(cs.AppendJSON(nil), Limits{}); err != nil {
		t.Errorf("the JSON of a version 3 set must decode: %v", err)
	}
	b, err := DecodeBinary(cs.AppendBinary(nil), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	j, _ := DecodeJSON(cs.AppendJSON(nil), Limits{})
	if b.Changes[0] != j.Changes[0] {
		t.Errorf("binary %+v, JSON %+v", b.Changes[0], j.Changes[0])
	}
	if err := cs.Check(); !errors.Is(err, ErrChangeSet) {
		t.Errorf("Check = %v, want ErrChangeSet", err)
	}
	if _, err := cs.MarshalJSON(); !errors.Is(err, ErrChangeSet) {
		t.Errorf("MarshalJSON = %v, want ErrChangeSet", err)
	}
	cs.Version = cs.MinVersion()
	if cs.Version != VersionTyped || cs.Check() != nil {
		t.Errorf("MinVersion %d, Check %v", cs.Version, cs.Check())
	}
	if (ChangeSet{}).MinVersion() != 1 || NewFocus(2).MinVersion() != 2 || NewScrollBy(2, "", "", 0).MinVersion() != 3 {
		t.Error("MinVersion of plain kinds")
	}
}

// Value is derived from Number and Number from Value, and what disagrees is an error.
func TestDecodersRejectInconsistentTypedValues(t *testing.T) {
	const pre = `{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"a",`
	bad := []string{
		`"value":"x","valueKind":"Boolean"}]}`,
		`"value":"true","valueKind":"Boolean","number":0}]}`,
		`"value":"false","valueKind":"Boolean","number":1}]}`,
		`"value":"x","valueKind":"Null"}]}`,
		`"value":"7","valueKind":"Number"}]}`,
	}
	for _, in := range bad {
		if _, err := DecodeJSON([]byte(pre+in), Limits{}); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", in, err)
		}
	}
	got, err := DecodeJSON([]byte(pre+`"value":"banana","valueKind":"Number","number":7}]}`), Limits{})
	if err != nil || got.Changes[0].Value != "7" || got.Changes[0].Number != 7 {
		t.Errorf("number: %+v %v", got, err)
	}
	// The same through the binary form: a boolean whose text is not true or false.
	b := ChangeSet{Version: 4, Sequence: 1, Changes: []Change{{Kind: SetProperty, Node: 2, Name: "a", Value: "banana", ValueKind: ValueBool}}}.AppendBinary(nil)
	if _, err := DecodeBinary(b, Limits{}); !errors.Is(err, ErrMalformed) {
		t.Errorf("binary boolean banana: %v", err)
	}
	if err := (Change{Kind: SetProperty, ValueKind: ValueNumber, Number: 7, Value: "banana"}).CheckValue(); err == nil {
		t.Error("CheckValue accepted Number 7 with Value banana")
	}
	if err := NewSetPropertyNumber(2, "n", math.NaN()).CheckValue(); err != nil {
		t.Error(err)
	}
}

// The public protocol description: Null carries the text "null" and a Boolean
// Number 1 or 0.
func TestProtocolFourWireShape(t *testing.T) {
	for c, want := range map[Change]string{
		NewSetPropertyNull(4, "p"):        `{"kind":"SetProperty","node":4,"name":"p","value":"null","valueKind":"Null"}`,
		NewSetPropertyBool(4, "p", true):  `{"kind":"SetProperty","node":4,"name":"p","value":"true","valueKind":"Boolean","number":1}`,
		NewSetPropertyBool(4, "p", false): `{"kind":"SetProperty","node":4,"name":"p","value":"false","valueKind":"Boolean","number":0}`,
	} {
		if got := string(c.AppendJSON(nil)); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		back, err := DecodeJSON([]byte(`{"version":4,"sequence":1,"changes":[`+want+`]}`), Limits{})
		if err != nil || back.Changes[0] != c {
			t.Errorf("%s: %+v %v", want, back, err)
		}
	}
	// A null written with an empty value reads as "null".
	got, err := DecodeJSON([]byte(`{"version":4,"sequence":1,"changes":[{"kind":"SetProperty","node":2,"name":"p","valueKind":"Null"}]}`), Limits{})
	if err != nil || got.Changes[0].Value != "null" {
		t.Errorf("%+v %v", got, err)
	}
}

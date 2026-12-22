package changeset

import (
	"bytes"
	"testing"
)

func seedCorpus(f *testing.F) {
	// window and document listeners (version 5) in both encodings
	global := ChangeSet{Version: VersionGlobal, Sequence: 1, Changes: []Change{{Kind: AddListener, Node: WindowNode, Name: "resize"}, {Kind: RemoveListener, Node: DocumentNode, Name: "keydown"}}}
	f.Add(global.AppendBinary(nil))
	f.Add(global.AppendJSON(nil))
	f.Add(sample().AppendBinary(nil))
	f.Add(sample().AppendJSON(nil))
	layer := ChangeSet{Version: VersionTopLayer, Sequence: 1, Changes: []Change{NewCloseDialogValue(2, ""), NewCloseDialog(2), NewForcePopover(3, true), NewExitFullscreen()}}
	f.Add(layer.AppendBinary(nil))
	f.Add(layer.AppendJSON(nil))
	f.Add([]byte{3, 1, 0})
	f.Add([]byte(`{"version":3,"sequence":1,"changes":[{"kind":"Focus","node":2}]}`))
	f.Add([]byte(`{"version":9}`))
	f.Add([]byte{})
}

// FuzzDecodeBinary: no input panics or allocates without bound, and what
// decodes re-encodes to the same bytes.
func FuzzDecodeBinary(f *testing.F) {
	seedCorpus(f)
	lim := Limits{MaxBytes: 1 << 16, MaxChanges: 1 << 10, MaxString: 1 << 12}
	f.Fuzz(func(t *testing.T, data []byte) {
		cs, err := DecodeBinary(data, lim)
		if err != nil {
			return
		}
		again := cs.AppendBinary(nil)
		if !bytes.Equal(again, data) {
			// Varints have one canonical form; non-canonical input may differ, but must decode to the same set.
			back, err := DecodeBinary(again, lim)
			if err != nil || !equalSets(back, cs) {
				t.Fatalf("re-encoding changed the set: %v", err)
			}
		}
	})
}

// FuzzDecodeJSON: no input panics, and what decodes encodes to JSON that
// decodes to the same set.
func FuzzDecodeJSON(f *testing.F) {
	seedCorpus(f)
	lim := Limits{MaxBytes: 1 << 16, MaxChanges: 1 << 10, MaxString: 1 << 12}
	f.Fuzz(func(t *testing.T, data []byte) {
		cs, err := DecodeJSON(data, lim)
		if err != nil {
			return
		}
		enc := cs.AppendJSON(nil)
		back, err := DecodeJSON(enc, lim)
		if err != nil {
			t.Fatalf("own output does not decode: %v\n%s", err, enc)
		}
		// Invalid UTF-8 becomes U+FFFD on the way out, so compare the second generation.
		if !bytes.Equal(back.AppendJSON(nil), enc) {
			t.Fatalf("JSON not stable:\n%s\n%s", enc, back.AppendJSON(nil))
		}
	})
}

func equalSets(a, b ChangeSet) bool {
	if a.Version != b.Version || a.Sequence != b.Sequence || len(a.Changes) != len(b.Changes) {
		return false
	}
	for i := range a.Changes {
		x, y := a.Changes[i], b.Changes[i]
		// A NaN is not == to itself (see Change.Number): compare the numbers by their text.
		if FormatNumber(x.Number) != FormatNumber(y.Number) {
			return false
		}
		x.Number, y.Number = 0, 0
		if x != y {
			return false
		}
	}
	return true
}

func BenchmarkEncodeJSON(b *testing.B) {
	cs := sample()
	var buf []byte
	b.ReportAllocs()
	for b.Loop() {
		buf = cs.AppendJSON(buf[:0])
	}
}

func BenchmarkDecodeJSON(b *testing.B) {
	js := sample().AppendJSON(nil)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := DecodeJSON(js, Limits{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeBinary(b *testing.B) {
	cs := sample()
	var buf []byte
	b.ReportAllocs()
	for b.Loop() {
		buf = cs.AppendBinary(buf[:0])
	}
}

func BenchmarkDecodeBinary(b *testing.B) {
	bin := sample().AppendBinary(nil)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := DecodeBinary(bin, Limits{}); err != nil {
			b.Fatal(err)
		}
	}
}

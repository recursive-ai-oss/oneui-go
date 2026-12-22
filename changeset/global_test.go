package changeset

import (
	"bytes"
	"testing"
)

// Listeners on the window and the document make a set version 5 and survive both
// encodings; JSON writes their ids as -1 and -2.
func TestGlobalListenersRoundTrip(t *testing.T) {
	cs := ChangeSet{Sequence: 1, Changes: []Change{
		{Kind: AddListener, Node: WindowNode, Name: "resize"},
		{Kind: RemoveListener, Node: DocumentNode, Name: "visibilitychange"},
	}}
	if cs.Version = cs.MinVersion(); cs.Version != VersionGlobal {
		t.Fatalf("version %d", cs.Version)
	}
	js, err := cs.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(js, []byte(`"node":-1`)) || !bytes.Contains(js, []byte(`"node":-2`)) {
		t.Fatalf("JSON %s", js)
	}
	fromJSON, err := DecodeJSON(js, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	bin := cs.AppendBinary(nil)
	fromBinary, err := DecodeBinary(bin, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []ChangeSet{fromJSON, fromBinary} {
		if len(got.Changes) != 2 || got.Changes[0] != cs.Changes[0] || got.Changes[1] != cs.Changes[1] {
			t.Fatalf("decoded %+v", got.Changes)
		}
	}
	// Another kind must not name them.
	bad := ChangeSet{Version: VersionGlobal, Sequence: 1, Changes: []Change{{Kind: Focus, Node: WindowNode}}}
	if _, err := DecodeBinary(bad.AppendBinary(nil), Limits{}); err == nil {
		t.Fatal("Focus of the window decoded")
	}
}

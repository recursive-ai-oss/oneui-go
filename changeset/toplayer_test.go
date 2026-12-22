package changeset_test

import (
	"bytes"
	"reflect"
	"testing"

	"recursiveai.org/go/oneui/changeset"
)

// A backend of release 1.1 compares a set's version with MaxVersion, so that
// constant must stay where it was for it to refuse the newer kinds.
func TestTopLayerSets(t *testing.T) {
	if changeset.MaxVersion != 4 {
		t.Fatalf("MaxVersion = %d", changeset.MaxVersion)
	}
	cs := changeset.ChangeSet{Version: changeset.VersionTopLayer, Sequence: 1, Changes: []changeset.Change{
		changeset.NewShowModal(2), changeset.NewShowDialog(2), changeset.NewCloseDialog(2),
		changeset.NewCloseDialogValue(2, ""), changeset.NewCloseDialogValue(2, "ok"),
		changeset.NewShowPopover(3), changeset.NewHidePopover(3), changeset.NewTogglePopover(3),
		changeset.NewForcePopover(3, false), changeset.NewRequestFullscreen(3), changeset.NewExitFullscreen(),
	}}
	if v := cs.MinVersion(); v <= changeset.MaxVersion || v != changeset.VersionTopLayer {
		t.Fatalf("MinVersion = %d", v)
	}
	if err := cs.Check(); err != nil {
		t.Fatal(err)
	}
	bin := cs.AppendBinary(nil)
	got, err := changeset.DecodeBinary(bin, changeset.Limits{})
	if err != nil || !reflect.DeepEqual(got, cs) {
		t.Fatalf("binary: %v\n%+v", err, got)
	}
	text := cs.AppendJSON(nil)
	got, err = changeset.DecodeJSON(text, changeset.Limits{})
	if err != nil || !bytes.Equal(got.AppendBinary(nil), bin) {
		t.Fatalf("json: %v\n%s", err, text)
	}
}

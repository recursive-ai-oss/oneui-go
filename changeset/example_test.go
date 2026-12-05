package changeset_test

import (
	"fmt"

	"recursiveai.org/go/oneui/changeset"
)

func ExampleChangeSet_AppendJSON() {
	cs := changeset.ChangeSet{Version: changeset.Version, Sequence: 1, Changes: []changeset.Change{
		changeset.NewCreateElement(2, "p"),
		changeset.NewSetAttribute(2, "class", "note"),
		changeset.NewInsert(changeset.Root, 2, changeset.NodeID(0)),
	}}
	fmt.Println(string(cs.AppendJSON(nil)))
	// Output: {"version":3,"sequence":1,"changes":[{"kind":"CreateElement","node":2,"name":"p"},{"kind":"SetAttribute","node":2,"name":"class","value":"note"},{"kind":"Insert","node":1,"other":2}]}
}

func ExampleDecodeBinary() {
	cs := changeset.ChangeSet{Version: changeset.Version, Sequence: 7, Changes: []changeset.Change{
		changeset.NewCreateText(2, "hi"),
	}}
	wire := cs.AppendBinary(nil)
	// Input from outside is bounded: the zero Limits means the defaults, and
	// a tighter bound is one field away.
	got, err := changeset.DecodeBinary(wire, changeset.Limits{MaxChanges: 100})
	fmt.Println(got.Sequence, got.Changes[0].Value, err)
	_, err = changeset.DecodeBinary(wire[:3], changeset.Limits{})
	fmt.Println(err != nil)
	// Output:
	// 7 hi <nil>
	// true
}

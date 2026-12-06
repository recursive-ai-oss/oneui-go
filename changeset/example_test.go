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

func ExampleNewSetPropertyNumber() {
	c := changeset.NewSetPropertyNumber(4, "volume", 0.5)
	fmt.Println(string(c.AppendJSON(nil)), c.MinVersion())
	// Output: {"kind":"SetProperty","node":4,"name":"volume","value":"0.5","valueKind":"Number","number":0.5} 4
}

// A boolean carries Number 1 or 0 and null the text "null", so a sink that
// ignores the typed members still sets the same text.
func ExampleNewSetPropertyBool() {
	fmt.Println(string(changeset.NewSetPropertyBool(4, "muted", true).AppendJSON(nil)))
	fmt.Println(string(changeset.NewSetPropertyNull(4, "poster").AppendJSON(nil)))
	// Output:
	// {"kind":"SetProperty","node":4,"name":"muted","value":"true","valueKind":"Boolean","number":1}
	// {"kind":"SetProperty","node":4,"name":"poster","value":"null","valueKind":"Null"}
}

func ExampleNewSetPropertyText() {
	c := changeset.NewSetPropertyText(4, "src", "a.mp4")
	fmt.Println(string(c.AppendJSON(nil)))
	// Output: {"kind":"SetProperty","node":4,"name":"src","value":"a.mp4","valueKind":"Text"}
}

// A producer that writes sets by hand stamps each with the lowest version that
// can express its changes.
func ExampleChangeSet_MinVersion() {
	changes := []changeset.Change{changeset.NewCreateElement(2, "x-player"), changeset.NewSetPropertyBool(2, "muted", true)}
	cs := changeset.ChangeSet{Sequence: 1, Changes: changes}
	cs.Version = cs.MinVersion()
	fmt.Println(cs.Version, cs.Check())
	cs.Version = 3
	fmt.Println(cs.Check() != nil)
	// Output:
	// 4 <nil>
	// true
}

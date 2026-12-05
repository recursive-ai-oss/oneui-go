package dom_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// build writes a button that records its clicks, as a component would.
func build() *dom.Document {
	d := dom.New()
	_ = d.Apply(changeset.ChangeSet{Version: changeset.Version, Sequence: 1, Changes: []changeset.Change{
		changeset.NewCreateElement(2, "button"),
		changeset.NewSetAttribute(2, "class", "primary"),
		changeset.NewCreateText(3, "Save"),
		changeset.NewInsert(2, 3, changeset.NodeID(0)),
		changeset.NewInsert(changeset.Root, 2, changeset.NodeID(0)),
		changeset.NewAddListener(2, "click"),
	}})
	return d
}

func ExampleDocument_Click() {
	d := build()
	d.SetDispatcher(dispatcherFunc(func(n changeset.NodeID, ev *changeset.Event) {
		fmt.Println("node", n, "got", ev.Type)
	}))
	if err := d.Click("button.primary"); err != nil {
		fmt.Println(err)
	}
	// Output: node 2 got click
}

type dispatcherFunc func(changeset.NodeID, *changeset.Event)

func (f dispatcherFunc) Dispatch(n changeset.NodeID, ev *changeset.Event) { f(n, ev) }

func ExampleDocument_FindByRole() {
	d := build()
	for _, n := range d.FindByRole("button", "Save") {
		fmt.Println(n.Tag(), n.TextContent())
	}
	// Output: button Save
}

func ExampleDocument_Query() {
	d := build()
	_, err := d.Query("a.missing")
	fmt.Println(errors.Is(err, dom.ErrNotFound))
	n, _ := d.Query("button")
	n.Click() // the same action, on a node in hand
	fmt.Println(d.HTML())
	// Output:
	// true
	// <button class="primary">Save</button>
}

// Package slots is a component whose slot content reads the parent's state, and a list whose rows
// call methods of the row type.
package slots

import "recursiveai.org/go/oneui"

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Button is a button that shows whatever its parent puts inside it.
type Button struct {
	oneui.Base
	OnClick func() `oneui:"param"`
	// OnPick is called with the button's Value when it is clicked.
	OnPick func(string) `oneui:"param"`
	// OnFlag is called with whether the button is wide.
	OnFlag func(bool) `oneui:"param"`
	Value  string     `oneui:"param"`
	Style  Style      `oneui:"param"`
	Wide   bool       `oneui:"param"`
}

// Style is a named string type: a template can pass a string literal as a Style parameter.
type Style string

// Styles a Button can have.
const StyleOutline Style = "outline"

// Page puts its own state into the Button's slot.
type Page struct {
	oneui.Base
	Count  int    `oneui:"state"`
	Picked string `oneui:"state"`
	Flag   bool   `oneui:"state"`
	Rows   []Line `oneui:"state"`
}

// Line is one row of the list.
type Line struct {
	Title string
	Level int
}

// IsHeader reports whether the row is a heading.
func (l Line) IsHeader() bool { return l.Level == 0 }

// Label is the text shown for the row, with a prefix.
func (l Line) Label(prefix string) string { return prefix + l.Title }

// Inc counts a click.
func (p *Page) Inc() { p.SetCount(p.Count + 1) }

// click calls the parent's callback.
func (b *Button) click() {
	if b.OnClick != nil {
		b.OnClick()
	}
	if b.OnPick != nil {
		b.OnPick(b.Value)
	}
	if b.OnFlag != nil {
		b.OnFlag(b.Wide)
	}
}

// Pick remembers the value a button reported.
func (p *Page) Pick(v string) { p.SetPicked(v) }

// Mark remembers the flag a button reported.
func (p *Page) Mark(b bool) { p.SetFlag(b) }

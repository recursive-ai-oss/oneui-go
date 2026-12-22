package feed

import "recursiveai.org/go/oneui"

// Button is a styled button that hands the attributes of its tag to the
// button element it wraps.
type Button struct {
	oneui.Base
	Variant string `oneui:"param"`
	Dim     string `oneui:"state"`
	Presses int    `oneui:"state"`
}

// Pressed counts the clicks the component handles itself.
func (b *Button) Pressed() { b.SetPresses(b.Presses + 1) }

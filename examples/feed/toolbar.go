package feed

import "recursiveai.org/go/oneui"

// Toolbar writes on its children's tags names they also write themselves: a
// name the caller writes is the caller's, and classes are each side's own.
type Toolbar struct {
	oneui.Base
	// Passed on to the pill's parameters.
	Tone string `oneui:"state"`
	Hint string `oneui:"state"`
	N    int    `oneui:"state"`
	Busy bool   `oneui:"state"`
	// Written on the pill's tag.
	Extra string `oneui:"state"`
	Wide  bool   `oneui:"state"`
	Num   int    `oneui:"state"`
	Off   bool   `oneui:"state"`
	Color string `oneui:"state"`

	Query string `oneui:"state"`
	Agree bool   `oneui:"state"`
	Size  uint64 `oneui:"state"`
	Port  Port   `oneui:"state"`
}

// Port is a named unsigned type, for a two-way binding.
type Port uint16

// Pill is a button that writes attributes, classes and styles of its own.
type Pill struct {
	oneui.Base
	Tone string `oneui:"param"`
	Hint string `oneui:"param"`
	N    int    `oneui:"param"`
	Busy bool   `oneui:"param"`
}

// Check is a checkbox with a binding of its own, which its caller may also bind.
type Check struct {
	oneui.Base
	Own bool `oneui:"state"`
}

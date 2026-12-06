// Package types shows templates that use types declared elsewhere: a list of
// structs from another package of the module, a pointer parameter and a
// callback with two arguments.
package types

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/examples/types/md"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Cfg is shared with the child components by pointer.
type Cfg struct{ Name string }

// Title is callable from a template: {Conf.Title()}.
func (c *Cfg) Title() string { return "T:" + c.Name }

// A lists blocks of another package, each with its own list of spans.
type A struct {
	oneui.Base
	Blocks []md.Block           `oneui:"state"`
	Pick   func(string, string) `oneui:"param"`
	Conf   *Cfg                 `oneui:"param"`
	Ext    *md.Block            `oneui:"state"`
	Cfgs   []*Cfg               `oneui:"state"`
	N      int                  `oneui:"state"`
}

// Hit calls the callback with two arguments.
func (a *A) Hit(s string) { a.Pick(s, "x") }

// Note is a list item with its own element reference. A list of *Note lets a
// template write ref="{n.Box}" and bind one reference per row.
type Note struct {
	Text string
	Box  oneui.ElementRef
}

// Notes shows per-row element references.
type Notes struct {
	oneui.Base
	List []*Note `oneui:"state"`
}

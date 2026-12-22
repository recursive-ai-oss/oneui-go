package rt

import (
	"slices"
	"strings"

	"recursiveai.org/go/oneui"
)

// ClassSet holds the classes of a forward-attrs element. The component and its
// caller each add and remove only their own: a class several of their sources
// hold stays on the element until all of them have dropped it.
type ClassSet struct {
	ctx  *oneui.Context
	node oneui.NodeID
	held map[string]int
}

// Classes returns an empty class set for the element n.
func (s *Scope) Classes(n oneui.NodeID) *ClassSet {
	return &ClassSet{ctx: s.Ctx, node: n, held: map[string]int{}}
}

// OnClasses sets how a caller adds its classes: [Scope.Forward] calls f with the
// set of the element, and the bindings f makes live in s.
func (s *Scope) OnClasses(f func(*ClassSet)) { s.classes = f }

func (c *ClassSet) add(name string) {
	if c.held[name]++; c.held[name] == 1 {
		c.ctx.SetClass(c.node, name, true)
	}
}

func (c *ClassSet) drop(name string) {
	if c.held[name]--; c.held[name] == 0 {
		delete(c.held, name)
		c.ctx.SetClass(c.node, name, false)
	}
}

// tokens splits a class attribute value and drops repeats, so that one source
// holds each of its classes once.
func tokens(list string) []string {
	var out []string
	for _, t := range strings.Fields(list) {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// Static adds the classes of a class attribute with no bindings.
func (c *ClassSet) Static(list string) {
	for _, t := range tokens(list) {
		c.add(t)
	}
}

// Value binds the classes of a class attribute with bindings, run by s.
func (c *ClassSet) Value(s *Scope, mask uint64, always bool, f func() string) {
	var last []string
	apply := func() {
		next := tokens(f())
		for _, t := range next {
			if !slices.Contains(last, t) {
				c.add(t)
			}
		}
		for _, t := range last {
			if !slices.Contains(next, t) {
				c.drop(t)
			}
		}
		last = next
	}
	apply()
	s.add(mask, always, apply)
}

// Toggle binds one class:name directive, run by s.
func (c *ClassSet) Toggle(s *Scope, name string, mask uint64, always bool, f func() bool) {
	on := false
	apply := func() {
		if v := f(); v != on {
			on = v
			if v {
				c.add(name)
			} else {
				c.drop(name)
			}
		}
	}
	apply()
	s.add(mask, always, apply)
}

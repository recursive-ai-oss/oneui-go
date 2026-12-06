package types

import "recursiveai.org/go/oneui"

// B passes a pointer and a two-argument callback to A.
type B struct {
	oneui.Base
	Cfg  *Cfg   `oneui:"state"`
	Last string `oneui:"state"`
}

// Got records the callback's arguments.
func (b *B) Got(k, v string) { b.SetLast(k + "=" + v) }

// OnScroll is a handler for a scroll event.
func (b *B) OnScroll(e *oneui.Event) { b.SetLast(e.Type) }

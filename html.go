package oneui

import (
	"errors"
	"io"
)

// HTMLRenderer is implemented by every component `oneui generate` compiled: RenderHTML writes the
// component's markup for its current state to w, without mounting it. It creates no nodes and no
// change sets, so it is the way to produce a first paint or a server-rendered page. The markup is
// the canonical serialisation a reference document holds after a mount (see package dom): the class
// list, then the other attributes in name order, then the inline style. Stylesheets, event handlers
// and lifecycle callbacks are not part of it.
type HTMLRenderer interface {
	Component
	RenderHTML(w io.Writer) error
}

// ErrNotRenderable is returned by [RenderHTML] for a component that has no RenderHTML method, for
// instance one written by hand.
var ErrNotRenderable = errors.New("the component has no RenderHTML method")

// RenderHTML writes the markup of c, for its current state, to w. It is the root-level form of the
// RenderHTML method every generated component has, for code that holds a [Component]. It returns
// [ErrNotRenderable] (wrapped) when c is not generated, and the first error w returned otherwise.
func RenderHTML(w io.Writer, c Component) error {
	r, ok := c.(HTMLRenderer)
	if !ok {
		return ErrNotRenderable
	}
	return r.RenderHTML(w)
}

package oneui

import (
	"errors"
	"fmt"
	"io"
)

// HTMLRenderer is implemented by every component `oneui generate` compiled. RenderHTML writes the
// component's markup for its current state to w, without mounting it: no nodes and no change sets
// are created, which makes it the way to produce a first paint or a server-rendered page. The
// generated method is the primary way to call it; [RenderHTML] is the adapter for a [Component]
// held as an interface.
//
// # RenderHTML or mount?
//
// A child component is built from the parameters its parent passes and shows its default state,
// not state a user changed in a mounted child. The markup is a snapshot of the struct's fields:
// lifecycle callbacks (mount, dispose, timers) do not run, so state they would set is not there,
// and values a user typed live in the document, not in the struct, so they are absent. Stylesheets
// and event listeners are not part of the markup; deliver the CSS separately. Elements carry the
// data-oui-<hash> attribute their stylesheet scope needs. A bound value is written as the HTML
// attribute with the same meaning (value, checked; a textarea's value as its content; a select
// gets none). The text is the HTML Standard's serialisation ("Serializing HTML fragments"), except
// that U+00A0 is written as the character and not as &nbsp;.
//
// Mounting over markup this wrote is not supported: a mount builds its own nodes and does not adopt
// existing ones (there is no hydration), so replace the server's markup with the mounted
// component's nodes.
//
// # Errors and threads
//
// On error the output is incomplete: it may hold a prefix of the page. The error is the first one
// w returned, as is. A panic in a template expression propagates. RenderHTML reads the component
// without synchronisation, so it must not run at the same time as a setter of the same component;
// renders of different components may run concurrently.
type HTMLRenderer interface {
	RenderHTML(w io.Writer) error
}

// ErrNotRenderable is wrapped by the error [RenderHTML] returns for a component that has no
// RenderHTML method, for instance one written by hand. Test for it with [errors.Is].
var ErrNotRenderable = errors.New("oneui: component has no RenderHTML method")

// RenderHTML writes the markup of c, for its current state, to w. It is the form of the RenderHTML
// method every generated component has, for code that holds a [Component] (the argument order is
// that of [fmt.Fprint]: the writer first). It returns an error wrapping [ErrNotRenderable] when c
// has no such method, and otherwise the method's result. A value that is not a Component but has the
// method is called directly. See [HTMLRenderer] for what the markup contains, when to mount
// instead, and the error and thread rules.
func RenderHTML(w io.Writer, c Component) error {
	r, ok := c.(HTMLRenderer)
	if !ok {
		return fmt.Errorf("oneui: %T: %w", c, ErrNotRenderable)
	}
	return r.RenderHTML(w)
}

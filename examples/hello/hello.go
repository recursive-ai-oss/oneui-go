// Package hello is the component of the README's first example.
package hello

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

import (
	"io"

	"recursiveai.org/go/oneui"
)

// Hello counts clicks.
type Hello struct {
	oneui.Base
	Count int `oneui:"state"`
}

// Increment is the click handler named in Hello.html; SetCount is generated.
func (h *Hello) Increment() { h.SetCount(h.Count + 1) }

// Render writes the markup for one click.
func Render(w io.Writer) error {
	h := &Hello{}
	h.Increment()
	return oneui.RenderHTML(w, h)
}

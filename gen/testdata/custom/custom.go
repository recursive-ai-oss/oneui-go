package custom

import "recursiveai.org/go/oneui"

// Note has its own element reference, so a list of *Note can bind one per row.
type Note struct {
	Text string
	Box  oneui.ElementRef
}

// Board uses a custom element, a reference per row and a pointer.
type Board struct {
	oneui.Base
	Notes []*Note `oneui:"state"`
	Pin   *Note   `oneui:"state"`
	Color string  `oneui:"state"`
	On    bool    `oneui:"state"`
}

// Changed handles the custom element's event.
func (b *Board) Changed(e *oneui.Event) { b.SetColor(e.Type) }

package renderdiff

import "recursiveai.org/go/oneui"

// Item is one row of Page's list.
type Item struct {
	ID    int
	Title string
	Done  bool
	Tags  []string
}

// Page uses classes, bound and optional attributes, inline style, two-way bindings, if chains,
// nested each blocks, a child with slots, void elements and SVG.
type Page struct {
	oneui.Base
	Title string   `oneui:"state"`
	Count int      `oneui:"state"`
	Ratio float64  `oneui:"state"`
	Big   int64    `oneui:"state"`
	Open  bool     `oneui:"state"`
	On    bool     `oneui:"state"`
	Color string   `oneui:"state"`
	Extra string   `oneui:"state"`
	Items []Item   `oneui:"state"`
	Names []string `oneui:"state"`
}

// Level is a computed value read like a field.
func (p *Page) Level() int { return p.Count % 4 }

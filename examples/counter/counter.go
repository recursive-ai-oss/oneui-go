// Package counter is a component written for `oneui generate`: a template, a stylesheet and this struct.
package counter

import "recursiveai.org/go/oneui"

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

type Todo struct {
	ID    int
	Title string
	Done  bool
}

type Counter struct {
	oneui.Base
	Count int    `oneui:"state"`
	Name  string `oneui:"state"`
	Items []Todo `oneui:"state"`
	Open  bool   `oneui:"state"`
	Box   oneui.ElementRef
}

func (c *Counter) Increment() { c.SetCount(c.Count + 1) }
func (c *Counter) Toggle(id int) {
	for i := range c.Items {
		if c.Items[i].ID == id {
			c.Items[i].Done = !c.Items[i].Done
		}
	}
	c.NotifyItemsChanged()
}

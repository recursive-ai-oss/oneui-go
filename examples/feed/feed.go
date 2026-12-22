// Package feed shows a list that scrolls to an item by its key and follows its
// own scrolling; a child component whose parameters are a named string type and
// callbacks that take arguments; components that pass the attributes of their
// tag on to an element (forward-attrs); and listeners on the window and the
// document.
package feed

import "recursiveai.org/go/oneui"

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Tone is the look of a [Chip].
type Tone string

// The tones.
const (
	ToneQuiet Tone = "quiet"
	ToneLoud  Tone = "loud"
)

// Message is one item of a [Feed]. The list holds pointers, so each row can
// bind the Box of its own item.
type Message struct {
	ID   string
	Text string
	Box  oneui.ElementRef
}

// Feed lists messages and can scroll any of them into view.
type Feed struct {
	oneui.Base
	Messages  []*Message `oneui:"state"`
	Kind      string     `oneui:"state"`
	Picked    string     `oneui:"state"`
	Pinned    bool       `oneui:"state"`
	Scrolls   int        `oneui:"state"`
	Fade      string     `oneui:"state"`
	Query     string     `oneui:"state"`
	Saves     int        `oneui:"state"`
	Listening bool       `oneui:"state"`
	Keys      int        `oneui:"state"`
	Width     float64    `oneui:"state"`
	Away      bool       `oneui:"state"`
}

// Jump scrolls the message with the given ID to the top of the list. It reports
// false when no mounted row has that ID.
func (f *Feed) Jump(id string) bool {
	for _, m := range f.Messages {
		if m.ID == id {
			return m.Box.ScrollIntoView(oneui.ScrollAlignStart, oneui.ScrollAlignNearest, oneui.BehaviorAuto) == nil
		}
	}
	return false
}

// Scrolled counts the scroll events of the list.
func (f *Feed) Scrolled() { f.SetScrolls(f.Scrolls + 1) }

// Choose records what a chip reported.
func (f *Feed) Choose(id string, tone Tone) { f.SetPicked(id + " " + string(tone)) }

// Resized records the width of the window.
func (f *Feed) Resized(e *oneui.Event) { f.SetWidth(e.InnerWidth) }

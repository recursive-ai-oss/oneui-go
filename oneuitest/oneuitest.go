// Package oneuitest mounts a component in the reference document for tests.
//
// [Mount] wires a document, a context and a manual clock together, mounts the
// component and returns a [Page]. Page methods act the way a user does (click,
// type), apply what the component did, and fail the test on any error, so a
// component test is a few lines:
//
//	page := oneuitest.Mount(t, &counter.Counter{})
//	page.Click("button")
//	if got := page.Text("button"); got != "Clicked 1 times" {
//		t.Fatal(got)
//	}
//
// A Page belongs to the test's goroutine. The document and context are fields
// for the checks the methods do not cover.
package oneuitest

import (
	"testing"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

// Page is a component mounted in a reference document.
type Page struct {
	tb testing.TB
	// Doc is the document the component writes to.
	Doc *dom.Document
	// Ctx is the context the component is mounted in.
	Ctx *oneui.Context
	// Clock is the manual scheduler behind the component's timers; see
	// [Page.Advance].
	Clock *oneui.ManualScheduler
}

// Mount mounts c in a fresh document and returns the page. Options are passed
// to [oneui.New] after the manual clock, so a [oneui.WithScheduler] among them
// replaces it. Mount fails the test if the component cannot be mounted.
func Mount(tb testing.TB, c oneui.Component, opts ...oneui.Option) *Page {
	tb.Helper()
	doc := dom.New()
	clock := &oneui.ManualScheduler{}
	ctx := oneui.New(doc, append([]oneui.Option{oneui.WithScheduler(clock)}, opts...)...)
	p := &Page{tb: tb, Doc: doc, Ctx: ctx, Clock: clock}
	if err := ctx.Mount(c); err != nil {
		tb.Fatalf("oneuitest: mount: %v", err)
	}
	p.commit()
	return p
}

// commit applies what the component recorded and fails the test on a sink or
// handler problem the context reported.
func (p *Page) commit() {
	p.tb.Helper()
	if err := p.Ctx.Commit(); err != nil {
		p.tb.Fatalf("oneuitest: %v", err)
	}
}

// Click clicks the first element matching the CSS selector, as a browser
// would (focus moves, a checkbox toggles, listeners run), and applies the
// result. It fails the test when nothing matches.
func (p *Page) Click(selector string) {
	p.tb.Helper()
	if err := p.Doc.Click(selector); err != nil {
		p.tb.Fatalf("oneuitest: click %q: %v", selector, err)
	}
	p.commit()
}

// Type sets the value of the first element matching the selector to text and
// raises an input event, as typing does, then applies the result.
func (p *Page) Type(selector, text string) {
	p.tb.Helper()
	if err := p.Doc.Input(selector, text, false); err != nil {
		p.tb.Fatalf("oneuitest: type into %q: %v", selector, err)
	}
	p.commit()
}

// Press presses and releases key (a KeyboardEvent.key value such as "Enter")
// on the first element matching the selector, with its default action: Enter
// in a text field submits its form, as in a browser. It applies the result and
// fails the test when nothing matches.
func (p *Page) Press(selector, key string) {
	p.tb.Helper()
	if err := p.Doc.PressOn(selector, key, 0); err != nil {
		p.tb.Fatalf("oneuitest: press %q on %q: %v", key, selector, err)
	}
	p.commit()
}

// Text returns the text content of the first element matching the selector.
// It fails the test when nothing matches.
func (p *Page) Text(selector string) string {
	p.tb.Helper()
	s, err := p.Doc.Text(selector)
	if err != nil {
		p.tb.Fatalf("oneuitest: text of %q: %v", selector, err)
	}
	return s
}

// HTML returns the document's markup, for failure messages and comparisons.
func (p *Page) HTML() string { return p.Doc.HTML() }

// Advance moves the manual clock forward by d, runs the timers that fall due
// and applies the result.
func (p *Page) Advance(d time.Duration) {
	p.tb.Helper()
	p.Clock.Advance(d)
	p.commit()
}

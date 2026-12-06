package slots_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui/examples/slots"
	"recursiveai.org/go/oneui/oneuitest"
)

// TestSlotReadsParentState runs in both builds (go test, and go test -tags oneui_reload): content a
// parent passes into a slot follows the parent's state.
func TestSlotReadsParentState(t *testing.T) {
	p := &slots.Page{}
	page := oneuitest.Mount(t, p)
	if got := page.Text("button"); got != "Clicked 0 times" {
		t.Fatalf("mounted: %s", page.HTML())
	}
	page.Click("button")
	if got := page.Text("button"); got != "Clicked 1 times" || p.Count != 1 {
		t.Fatalf("after a click: %s", page.HTML())
	}
	p.SetCount(5)
	page.Ctx.Commit()
	if got := page.Text("button"); got != "Clicked 5 times" {
		t.Fatalf("after SetCount: %s", page.HTML())
	}
}

// TestRowMethods checks that a template can call exported methods of the row type.
func TestRowMethods(t *testing.T) {
	p := &slots.Page{Rows: []slots.Line{{Title: "Top", Level: 0}, {Title: "Sub", Level: 1}}}
	page := oneuitest.Mount(t, p)
	h := page.HTML()
	if !strings.Contains(h, "&gt; Top") || !strings.Contains(h, "&gt; Sub") {
		t.Fatalf("labels: %s", h)
	}
	if strings.Count(h, `class="head"`) != 1 {
		t.Fatalf("only the first row is a header: %s", h)
	}
	p.SetRows([]slots.Line{{Title: "Sub", Level: 1}, {Title: "Top", Level: 0}})
	page.Ctx.Commit()
	if !strings.Contains(page.HTML(), `class="head"`) {
		t.Fatalf("after reorder: %s", page.HTML())
	}
}

// TestCallbackArguments checks callbacks that take arguments (func(string), func(bool)) and a
// parameter of a named string type given as a literal.
func TestCallbackArguments(t *testing.T) {
	p := &slots.Page{}
	page := oneuitest.Mount(t, p)
	page.Click("button:nth-of-type(2)")
	if p.Picked != "one" || !p.Flag {
		t.Fatalf("picked %q flag %v: %s", p.Picked, p.Flag, page.HTML())
	}
	if got := page.Text("p"); got != "one/true" {
		t.Fatalf("text %q", got)
	}
}

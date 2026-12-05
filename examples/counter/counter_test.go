//go:build !oneui_reload

package counter_test

import (
	"testing"

	"recursiveai.org/go/oneui/examples/counter"
	"recursiveai.org/go/oneui/oneuitest"
)

func TestCounter(t *testing.T) {
	c := &counter.Counter{Items: []counter.Todo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}}}
	page := oneuitest.Mount(t, c)
	if got := page.Text("button"); got != "Clicked 0 times" {
		t.Fatalf("mounted html: %s", page.HTML())
	}
	page.Click("button")
	if got := page.Text("button"); got != "Clicked 1 times" || c.Count != 1 {
		t.Fatalf("after a click: %s", page.HTML())
	}
	c.SetItems([]counter.Todo{{ID: 2, Title: "b"}, {ID: 1, Title: "a"}})
	page.Click("li")
	if !c.Items[0].Done {
		t.Fatalf("the first row is the second item: %+v", c.Items)
	}
}

// BenchmarkUpdate measures one state change of a mounted component, through the commit.
func BenchmarkUpdate(b *testing.B) {
	c := &counter.Counter{Items: []counter.Todo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}}}
	ctx := oneuitest.Mount(b, c).Ctx
	b.ReportAllocs()
	for b.Loop() {
		c.SetCount(c.Count + 1)
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}

//go:build !oneui_reload

package counter_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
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

// TestRenderHTMLMatchesMount holds the string renderer to the reference document: for each state,
// the markup RenderHTML writes is byte-identical to the document's serialisation after a mount.
func TestRenderHTMLMatchesMount(t *testing.T) {
	states := []*counter.Counter{
		{},
		{Count: 3, Name: `a "quoted" <b> & c`, Open: true, Items: []counter.Todo{{ID: 1, Title: "x < y & z", Done: true}, {ID: 2, Title: "b"}}},
		{Count: 2, Name: "é", Items: []counter.Todo{{ID: 7, Title: ""}}},
	}
	for i, c := range states {
		var sb strings.Builder
		if err := oneui.RenderHTML(&sb, c); err != nil {
			t.Fatal(err)
		}
		page := oneuitest.Mount(t, c)
		if got, want := sb.String(), page.HTML(); got != want {
			t.Errorf("state %d:\nRenderHTML: %s\nmount:      %s", i, got, want)
		}
	}
}

func ExampleRenderHTML() {
	c := &counter.Counter{Count: 3, Name: "Ada", Items: []counter.Todo{{ID: 1, Title: "write", Done: true}}}
	var sb strings.Builder
	if err := oneui.RenderHTML(&sb, c); err != nil {
		panic(err)
	}
	fmt.Println(strings.ReplaceAll(sb.String(), ` data-oui-d8545ba2=""`, ""))
	// Output:
	// <div class="box"><button>Clicked 3 times</button><input .value="Ada"><p title="Hi Ada!">Ada</p><b>many</b><ul><li class="done">0: write</li></ul></div>
}

// BenchmarkRenderHTML is the string renderer on the same component.
func BenchmarkRenderHTML(b *testing.B) {
	c := &counter.Counter{Count: 3, Name: "Ada", Items: []counter.Todo{{ID: 1, Title: "write", Done: true}, {ID: 2, Title: "test"}}}
	b.ReportAllocs()
	for b.Loop() {
		if err := c.RenderHTML(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

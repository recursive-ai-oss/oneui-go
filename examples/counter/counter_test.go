//go:build !oneui_reload

package counter_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/counter"
)

func mount(tb testing.TB) (*dom.Document, *oneui.Context, *counter.Counter) {
	tb.Helper()
	doc := dom.New()
	ctx := oneui.New(doc)
	doc.SetDispatcher(ctx)
	c := &counter.Counter{Items: []counter.Todo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}}}
	if err := ctx.Mount(c); err != nil {
		tb.Fatal(err)
	}
	return doc, ctx, c
}

func TestCounter(t *testing.T) {
	doc, ctx, c := mount(t)
	if !strings.Contains(doc.HTML(), "Clicked 0 times") {
		t.Fatalf("mounted html: %s", doc.HTML())
	}
	if err := doc.Click("button"); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.HTML(), "Clicked 1 times") || c.Count != 1 {
		t.Fatalf("after a click: %s", doc.HTML())
	}
	c.SetItems([]counter.Todo{{ID: 2, Title: "b"}, {ID: 1, Title: "a"}})
	if err := doc.Click("li"); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !c.Items[0].Done {
		t.Fatalf("the first row is the second item: %+v", c.Items)
	}
}

// BenchmarkUpdate measures one state change of a mounted component, through the commit.
func BenchmarkUpdate(b *testing.B) {
	_, ctx, c := mount(b)
	b.ReportAllocs()
	for b.Loop() {
		c.SetCount(c.Count + 1)
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}

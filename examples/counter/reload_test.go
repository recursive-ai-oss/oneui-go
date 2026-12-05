//go:build oneui_reload

package counter_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/counter"
	"recursiveai.org/go/oneui/reload"
	rtreload "recursiveai.org/go/oneui/rt/reload"
)

func TestReload(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc)
	c := &counter.Counter{Items: []counter.Todo{{ID: 1, Title: "a"}}}
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	if err := doc.Input("input", "typed", false); err != nil {
		t.Fatal(err)
	}
	ctx.Commit()

	// Same expressions in a new arrangement: applied, and the typed text stays.
	res, err := reload.Template(c, `<div><input bind:value="Name"><p>{Name}</p></div>`)
	if err != nil || res.Status != reload.Applied {
		t.Fatalf("reload: %v %+v", err, res)
	}
	ctx.Commit()
	if h := doc.HTML(); !strings.Contains(h, `.value="typed"`) || !strings.Contains(h, ">typed</p>") {
		t.Fatalf("after reload: %s", h)
	}

	res, _ = reload.Template(c, `<p>{Count + 1}</p>`)
	if res.Status != reload.NeedsRebuild || len(res.Causes) != 1 || res.Causes[0].Col != 5 {
		t.Fatalf("new expression: %+v", res)
	}
	res, _ = reload.Template(c, `<div`)
	if res.Status != reload.Rejected || res.Diagnostics[0].ID != "OUI0004" {
		t.Fatalf("broken template: %+v", res)
	}
	if !strings.Contains(doc.HTML(), ">typed</p>") {
		t.Fatalf("a refused reload changed the document: %s", doc.HTML())
	}
	if v, ok := rtreload.State(c, "Name"); !ok || v != "typed" {
		t.Fatalf("state: %v %v", v, ok)
	}
}

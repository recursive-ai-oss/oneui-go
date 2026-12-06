package types

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/types/md"
)

func mount(t *testing.T, c oneui.Component) (*dom.Document, *oneui.Context) {
	t.Helper()
	d := dom.New()
	ctx := oneui.New(d, oneui.WithScheduler(&oneui.ManualScheduler{}))
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	return d, ctx
}

func TestNestedEachOverAnotherPackagesTypes(t *testing.T) {
	a := &A{Blocks: []md.Block{{Kind: "p", Spans: []md.Span{{Text: "a"}, {Text: "b"}}}, {Kind: "h", Spans: []md.Span{{Text: "c"}}}}}
	d, ctx := mount(t, a)
	if got := d.HTML(); !strings.Contains(got, "<ul><li>a</li><li>b</li></ul><ul><li>c</li></ul>") {
		t.Fatalf("mounted %s", got)
	}
	a.Blocks[1].Spans = append(a.Blocks[1].Spans, md.Span{Text: "d"})
	a.NotifyBlocksChanged()
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); !strings.Contains(got, "<ul><li>c</li><li>d</li></ul>") {
		t.Fatalf("after an append %s", got)
	}
}

func TestPointerParameterAndTwoArgumentCallback(t *testing.T) {
	var gotK, gotV string
	a := &A{Pick: func(k, v string) { gotK, gotV = k, v }}
	d, ctx := mount(t, a)
	if strings.Contains(d.HTML(), "T:") {
		t.Fatalf("nil pointer rendered: %s", d.HTML())
	}
	cfg := &Cfg{Name: "n"}
	a.SetConf(cfg)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); !strings.Contains(got, "<p>n T:n</p>") {
		t.Fatalf("with a pointer %s", got)
	}
	cfg.Name = "m" // changed behind the pointer
	a.NotifyConfChanged()
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); !strings.Contains(got, "<p>m T:m</p>") {
		t.Fatalf("after a change behind the pointer %s", got)
	}
	a.Hit("k")
	if gotK != "k" || gotV != "x" {
		t.Fatalf("callback got %q, %q", gotK, gotV)
	}
	a.SetCfgs([]*Cfg{cfg, {Name: "o"}})
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); !strings.Contains(got, "<i>m</i><i>o</i>") {
		t.Fatalf("list of pointers %s", got)
	}

	b := &B{Cfg: cfg}
	d2, ctx2 := mount(t, b)
	_ = ctx2
	if !strings.Contains(d2.HTML(), "T:m") {
		t.Fatalf("child got no pointer: %s", d2.HTML())
	}
}

func TestRefPerRow(t *testing.T) {
	a, b := &Note{Text: "a"}, &Note{Text: "b"}
	n := &Notes{List: []*Note{a, b}}
	d, ctx := mount(t, n)
	if !a.Box.IsBound() || !b.Box.IsBound() || a.Box.Node() == b.Box.Node() {
		t.Fatalf("references: %v %v", a.Box.IsBound(), b.Box.IsBound())
	}
	if err := b.Box.Focus(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); got != "<ul><li>a</li><li>b</li></ul>" {
		t.Fatalf("html %s", got)
	}
	n.SetList([]*Note{a})
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if b.Box.IsBound() || !a.Box.IsBound() {
		t.Fatalf("after removing b: a bound %v, b bound %v", a.Box.IsBound(), b.Box.IsBound())
	}
}

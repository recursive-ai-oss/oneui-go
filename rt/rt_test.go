package rt_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/rt"
)

func expectPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		msg, _ := r.(string)
		if !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want a message containing %q", r, want)
		}
	}()
	f()
}

// A generated file written for another runtime version stops the program at
// start-up with a message that says what to do.
func TestRequireRefusesAnotherVersion(t *testing.T) {
	rt.Require(rt.RuntimeVersion, "ok_oneui.go")
	expectPanic(t, "run go generate again", func() { rt.Require(rt.RuntimeVersion+1, "old_oneui.go") })
}

type bare struct{ oneui.Base }

func (*bare) Build(parent, before oneui.NodeID) {}
func (*bare) Update(uint64)                     {}

// Overwriting the runtime slot breaks Update; the panic names the component.
func TestUpdateWithoutScopeNamesTheComponent(t *testing.T) {
	c := &bare{}
	ctx := oneui.New(dom.New())
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	c.SetRuntime("something else")
	expectPanic(t, "*rt_test.bare has no update scope", func() { rt.Update(c, 1) })
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{{nil, ""}, {true, "true"}, {int8(-3), "-3"}, {uint16(7), "7"}, {1.5, "1.5"}, {float32(0.1), "0.1"}, {"s", "s"}} {
		if got := rt.Format(tc.in); got != tc.want {
			t.Errorf("Format(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

type item struct {
	ID   int
	Name string
}

// listOf is a hand-written component the way generated code builds an each
// block: row text reads the row (RowBit) and the suffix (state bit 1).
type listOf[T any] struct {
	oneui.Base
	Items  []T
	Suffix string
	id     func(T) int
	name   func(T) string
}

func (c *listOf[T]) Build(parent, before oneui.NodeID) {
	ctx := c.Context()
	s := rt.NewScope(ctx, &c.Base)
	ul := ctx.CreateElement("ul")
	rt.Each(s, ul, oneui.Append, false, 1<<0, false,
		func() []T { return c.Items },
		func(it T, _ int) int { return c.id(it) },
		func(s *rt.Scope, row *rt.Row[T], parent, before oneui.NodeID) {
			li := ctx.CreateElement("li")
			ctx.Insert(li, rt.Text(s, rt.RowBit|1<<1, false, func() string { return c.name(row.Item) + "/" + c.Suffix }), oneui.Append)
			s.Place(parent, li, before)
		})
	s.Place(parent, ul, before)
}

func (c *listOf[T]) Update(dirty uint64) { rt.Update(c, dirty) }

func texts(d *dom.Document) string {
	var out []string
	for n := range d.Elements() {
		if n.Tag() == "li" {
			out = append(out, n.TextContent())
		}
	}
	return strings.Join(out, ",")
}

// A row whose item did not change skips its row bindings, but a binding that
// also reads component state still runs when that state changes.
func TestEachSkipsUnchangedRowsButNotStateBindings(t *testing.T) {
	d := dom.New()
	c := &listOf[item]{Items: []item{{1, "a"}, {2, "b"}}, Suffix: "x",
		id: func(i item) int { return i.ID }, name: func(i item) string { return i.Name }}
	ctx := oneui.New(d, oneui.WithScheduler(&oneui.ManualScheduler{}))
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "a/x,b/x" {
		t.Fatalf("mounted %q", got)
	}
	c.Suffix = "y"
	c.Invalidate(1)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "a/y,b/y" {
		t.Fatalf("after a state change %q", got)
	}
	c.Items = []item{{1, "a"}, {2, "B"}}
	c.Invalidate(0)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "a/y,B/y" {
		t.Fatalf("after one item changed %q", got)
	}
	// The list and the suffix change together; the rows' items are equal, so
	// the each block's pass skips their row bindings but must run the one that
	// reads the suffix.
	c.Suffix = "z"
	c.Items = []item{{1, "a"}, {2, "B"}}
	c.Invalidate(0)
	c.Invalidate(1)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "a/z,B/z" {
		t.Fatalf("after the list and the suffix changed %q", got)
	}
}

// Items that hold a pointer can change behind an unchanged item value, so
// their rows are always re-read.
func TestEachRereadsRowsOfPointerItems(t *testing.T) {
	d := dom.New()
	a, b := &item{1, "a"}, &item{2, "b"}
	c := &listOf[*item]{Items: []*item{a, b}, id: func(i *item) int { return i.ID }, name: func(i *item) string { return i.Name }}
	ctx := oneui.New(d, oneui.WithScheduler(&oneui.ManualScheduler{}))
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	b.Name = "changed in place"
	c.Invalidate(0)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "a/,changed in place/" {
		t.Fatalf("after an in-place change %q", got)
	}
}

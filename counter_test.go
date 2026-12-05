package oneui_test

import (
	"strconv"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// counter is what `oneui generate` writes for
//
//	<button class="btn" on:click="Increment">Clicked {Count} times</button>
type counter struct {
	oneui.Base
	count   int
	text    oneui.NodeID
	mounted int
}

const bitCount = 0

func (c *counter) Count() int { return c.count }

func (c *counter) SetCount(v int) {
	if c.count == v {
		return
	}
	c.count = v
	c.Invalidate(bitCount)
}

func (c *counter) Build(parent, before oneui.NodeID) {
	ctx := c.Context()
	btn := ctx.CreateElement("button")
	ctx.SetAttribute(btn, "class", "btn")
	ctx.AddListener(btn, "click", func(*oneui.Event) { c.SetCount(c.count + 1) })
	a := ctx.CreateText("Clicked ")
	c.text = ctx.CreateText(strconv.Itoa(c.count))
	b := ctx.CreateText(" times")
	ctx.Insert(btn, a, oneui.Append)
	ctx.Insert(btn, c.text, oneui.Append)
	ctx.Insert(btn, b, oneui.Append)
	ctx.Insert(parent, btn, before)
	c.Adopt(btn)
}

func (c *counter) Update(dirty uint64) {
	if dirty&(1<<bitCount) != 0 {
		c.Context().SetText(c.text, strconv.Itoa(c.count))
	}
}

func (c *counter) OnMounted() { c.mounted++ }

func newDoc(t testing.TB) (*dom.Document, *oneui.Context) {
	t.Helper()
	d := dom.New()
	ctx := oneui.New(d)
	return d, ctx
}

func TestCounterMountClickUpdate(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	want := `<button class="btn">Clicked 0 times</button>`
	if got := d.HTML(); got != want {
		t.Fatalf("after mount: %s", got)
	}
	if c.mounted != 1 {
		t.Fatalf("OnMounted ran %d times", c.mounted)
	}
	before := len(d.Commits())
	if err := d.Click("button"); err != nil {
		t.Fatal(err)
	}
	if got := d.HTML(); got != `<button class="btn">Clicked 1 times</button>` {
		t.Fatalf("after click: %s", got)
	}
	// Only the one bound text node was written, in one change set.
	cs := d.Commits()[before:]
	if len(cs) != 1 || len(cs[0].Changes) != 1 || cs[0].Changes[0].Kind != changeset.SetText {
		t.Fatalf("commits after click: %+v", cs)
	}
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchCommitsOnce(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	n := len(d.Commits())
	ctx.Batch(func() {
		c.SetCount(1)
		c.SetCount(2)
		c.SetCount(3)
	})
	if got := len(d.Commits()) - n; got != 1 {
		t.Fatalf("a batch made %d commits", got)
	}
	if d.HTML() != `<button class="btn">Clicked 3 times</button>` {
		t.Fatal(d.HTML())
	}
	// Setting the same value again writes nothing.
	n = len(d.Commits())
	c.SetCount(3)
	if len(d.Commits()) != n {
		t.Fatal("a no-op set committed")
	}
}

func TestUnmountRemovesNodes(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	if err := ctx.Unmount(c); err != nil {
		t.Fatal(err)
	}
	if d.HTML() != "" || c.IsMounted() {
		t.Fatalf("html %q mounted %v", d.HTML(), c.IsMounted())
	}
	if d.Len() != 1 {
		t.Fatalf("%d nodes left", d.Len())
	}
	// Unmounting twice is harmless; so is a late setter.
	_ = ctx.Unmount(c)
	c.SetCount(9)
}

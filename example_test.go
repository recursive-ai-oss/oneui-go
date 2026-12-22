package oneui_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	todo "recursiveai.org/go/oneui/examples/counter"
)

// Clock is a component written by hand with the low-level API: it embeds
// oneui.Base, builds its nodes in Build and rewrites the text node in Update
// when state bit 0 is dirty. `oneui generate` writes the same shape from a
// template.
type Clock struct {
	oneui.Base
	Time string
	text oneui.NodeID
}

// SetTime changes the state and marks bit 0.
func (c *Clock) SetTime(t string) {
	if c.Time != t {
		c.Time = t
		c.Invalidate(0)
	}
}

func (c *Clock) Build(parent, before oneui.NodeID) {
	ctx := c.Context()
	p := ctx.CreateElement("p")
	c.text = ctx.CreateText(c.Time)
	ctx.Insert(p, c.text, oneui.Append)
	ctx.Insert(parent, p, before)
	c.Adopt(p) // unmounting the component removes it
}

func (c *Clock) Update(dirty uint64) {
	if dirty&1 != 0 {
		c.Context().SetText(c.text, c.Time)
	}
}

// A component is a struct that embeds Base. It is sealed: Build and Update
// are the whole contract, and only Base provides the rest.
// A listener on the window hears events wherever focus is. No node holds it, so
// it stays until it is removed: a component removes it when it is disposed.
func ExampleContext_AddListener() {
	doc := dom.New()
	ctx := oneui.New(doc)
	l := ctx.AddListener(oneui.WindowNode, "keydown", func(e *oneui.Event) { fmt.Println("key", e.Key) })
	if err := ctx.Commit(); err != nil {
		fmt.Println(err)
	}
	doc.RaiseOnWindow(oneui.Event{Type: "keydown", Key: "k"})
	l.Remove()
	if err := ctx.Commit(); err != nil {
		fmt.Println(err)
	}
	fmt.Println("listening:", doc.WindowListens("keydown"))
	// Output:
	// key k
	// listening: false
}

func ExampleComponent() {
	doc := dom.New()
	ctx := oneui.New(doc) // connects the document's events to the context
	clock := &Clock{Time: "12:00"}
	if err := ctx.Mount(clock); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(doc.HTML())
	clock.SetTime("12:01") // one change set, touching one text node
	fmt.Println(doc.HTML())
	// Output:
	// <p>12:00</p>
	// <p>12:01</p>
}

func ExampleContext() {
	doc := dom.New()
	ctx := oneui.New(doc)
	ctx.Batch(func() { // one change set for everything in the batch
		p := ctx.CreateElement("p")
		ctx.SetAttribute(p, "class", "note")
		ctx.Insert(p, ctx.CreateText("hello"), oneui.Append)
		ctx.Insert(oneui.Root, p, oneui.Append)
	})
	fmt.Println(doc.HTML(), len(doc.Commits()))
	// Output: <p class="note">hello</p> 1
}

func ExampleBase_Invalidate() {
	doc := dom.New()
	ctx := oneui.New(doc)
	clock := &Clock{Time: "a"}
	_ = ctx.Mount(clock)
	// Several changes in a batch produce one Update.
	ctx.Batch(func() {
		clock.SetTime("b")
		clock.SetTime("c")
	})
	fmt.Println(doc.HTML(), len(doc.Commits())) // the mount, then one update
	// Output: <p>c</p> 2
}

func ExampleManualScheduler() {
	doc := dom.New()
	clock := &oneui.ManualScheduler{}
	ctx := oneui.New(doc, oneui.WithScheduler(clock))
	n := 0
	_, _ = ctx.SetInterval(time.Second, func() { n++ })
	clock.Advance(3500 * time.Millisecond)
	fmt.Println(n)
	// Output: 3
}

func ExampleLoop() {
	loop := oneui.NewLoop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = loop.Run(ctx); close(done) }()
	result := make(chan string)
	loop.Post(func() { result <- "ran on the loop's goroutine" })
	fmt.Println(<-result)
	cancel()
	<-done
	fmt.Println(loop.Post(func() {})) // false: the loop is closed
	// Output:
	// ran on the loop's goroutine
	// false
}

func ExampleRows_Sync() {
	var log []string
	rows := oneui.NewRows(oneui.RowOps[string, string]{
		Create: func(i int, key string, before oneui.NodeID) string { log = append(log, "create "+key); return key },
		Move:   func(row string, before oneui.NodeID) { log = append(log, "move "+row) },
		Remove: func(row string) { log = append(log, "remove "+row) },
		First:  func(row string) oneui.NodeID { return 2 },
	}, oneui.Append)
	_ = rows.Sync([]string{"a", "b", "c"})
	log = nil
	_ = rows.Sync([]string{"a", "c", "d"}) // b goes, d is new, a and c stay put
	fmt.Println(log)
	// Output: [remove b create d]
}

// RenderHTML writes a component's markup for its current state, without mounting it.
func ExampleRenderHTML() {
	c := &todo.Counter{Count: 3, Name: "Ada", Items: []todo.Todo{{ID: 1, Title: "write", Done: true}}}
	var sb strings.Builder
	if err := oneui.RenderHTML(&sb, c); err != nil {
		panic(err)
	}
	// Elements carry a data-oui scope attribute, which this example leaves out.
	fmt.Println(regexp.MustCompile(` data-oui-[0-9a-f]+=""`).ReplaceAllString(sb.String(), ""))
	// Output:
	// <div class="box"><button>Clicked 3 times</button><input value="Ada"><p title="Hi Ada!">Ada</p><b>many</b><ul><li class="done">0: write</li></ul></div>
}

// A component written by hand has no RenderHTML method; the error says so.
func ExampleRenderHTML_notRenderable() {
	err := oneui.RenderHTML(io.Discard, &Clock{})
	fmt.Println(errors.Is(err, oneui.ErrNotRenderable))
	// Output: true
}

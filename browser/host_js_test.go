//go:build js && wasm

package browser_test

// These tests run in a real page: build the test binary for GOOS=js GOARCH=wasm and run it with
// rigs/browser/wasmtest.py of the conformance kit, which hosts it in headless Chrome. The page's
// DOM is the oracle: every expectation reads Chrome back.

import (
	"strconv"
	"syscall/js"
	"testing"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/changeset"
)

func document() js.Value { return js.Global().Get("document") }

// container adds a fresh element to the page for one test.
func container(t testing.TB) js.Value {
	t.Helper()
	el := document().Call("createElement", "div")
	document().Get("body").Call("appendChild", el)
	t.Cleanup(func() { el.Call("remove") })
	return el
}

func html(el js.Value) string { return el.Get("innerHTML").String() }

// counter is a hand-written component of the shape `oneui generate` writes for
//
//	<button class="btn" on:click="Increment">Clicked {Count} times</button>
type counter struct {
	oneui.Base
	count int
	text  oneui.NodeID
	btn   oneui.NodeID
	stop  bool
}

func (c *counter) Build(parent, before oneui.NodeID) {
	ctx := c.Context()
	c.btn = ctx.CreateElement("button")
	ctx.SetAttribute(c.btn, "class", "btn")
	ctx.AddListener(c.btn, "click", func(ev *oneui.Event) {
		c.count++
		c.Invalidate(0)
		if c.stop {
			ev.StopPropagation()
		}
		ev.PreventDefault()
	})
	a := ctx.CreateText("Clicked ")
	c.text = ctx.CreateText(strconv.Itoa(c.count))
	b := ctx.CreateText(" times")
	ctx.Insert(c.btn, a, 0)
	ctx.Insert(c.btn, c.text, 0)
	ctx.Insert(c.btn, b, 0)
	ctx.Insert(parent, c.btn, before)
	c.Adopt(c.btn)
}

func (c *counter) Update(dirty uint64) {
	if dirty&1 != 0 {
		c.Context().SetText(c.text, strconv.Itoa(c.count))
	}
}

func TestMountAndUpdate(t *testing.T) {
	root := container(t)
	c := &counter{}
	app, err := browser.Mount(root, c)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := html(root), `<button class="btn">Clicked 0 times</button>`; got != want {
		t.Fatalf("mounted: %s, want %s", got, want)
	}
	// A click through the page's own event path reaches the handler and updates one text node.
	btn := root.Get("firstChild")
	before := btn.Get("firstChild").Get("nextSibling")
	btn.Call("click")
	if c.count != 1 || html(root) != `<button class="btn">Clicked 1 times</button>` {
		t.Fatalf("after click: count %d, %s", c.count, html(root))
	}
	if !before.Equal(btn.Get("firstChild").Get("nextSibling")) {
		t.Fatal("the text node was replaced, not updated")
	}
	app.Unmount()
	if html(root) != "" {
		t.Fatalf("after unmount: %s", html(root))
	}
}

// Handlers' StopPropagation and PreventDefault reach the browser's event.
func TestEventFlags(t *testing.T) {
	root := container(t)
	c := &counter{stop: true}
	if _, err := browser.Mount(root, c); err != nil {
		t.Fatal(err)
	}
	outer := 0
	fn := js.FuncOf(func(js.Value, []js.Value) any { outer++; return nil })
	defer fn.Release()
	root.Call("addEventListener", "click", fn)
	ev := js.Global().Get("MouseEvent").New("click", map[string]any{"bubbles": true, "cancelable": true})
	notPrevented := root.Get("firstChild").Call("dispatchEvent", ev).Bool()
	if outer != 0 {
		t.Error("the click bubbled past a handler that stopped it")
	}
	if notPrevented {
		t.Error("PreventDefault did not reach the event")
	}
	c.stop = false
	root.Get("firstChild").Call("dispatchEvent", js.Global().Get("MouseEvent").New("click", map[string]any{"bubbles": true}))
	if outer != 1 {
		t.Errorf("the click should bubble when not stopped, outer = %d", outer)
	}
}

// Every change kind reaches the DOM.
func TestEveryKind(t *testing.T) {
	root := container(t)
	ctx, host, err := browser.NewContext(root)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	ctx.Batch(func() {
		div := ctx.CreateElement("div")
		ctx.SetAttribute(div, "id", "d")
		ctx.SetClass(div, "a", true)
		ctx.SetClass(div, "b", true)
		ctx.SetClass(div, "a", false)
		ctx.SetStyle(div, "color", "red")
		ctx.SetStyle(div, "--gap", "4px")
		ctx.SetStyle(div, "width", "10px")
		ctx.RemoveStyle(div, "width")
		ctx.SetAttribute(div, "data-x", "1")
		ctx.RemoveAttribute(div, "data-x")
		txt := ctx.CreateText("hi")
		ctx.SetText(txt, "hello")
		ctx.Insert(div, txt, 0)
		svg := ctx.CreateElementNS(changeset.SVGNamespace, "linearGradient")
		ctx.Insert(div, svg, 0)
		in := ctx.CreateElement("input")
		ctx.SetAttribute(in, "type", "checkbox")
		ctx.SetProperty(in, "checked", "true")
		ctx.Insert(oneui.Root, div, 0)
		ctx.Insert(oneui.Root, in, 0) // appended after div
		ctx.Move(oneui.Root, in, div) // and moved before it
		ctx.AddStyleSheet("k", ".a{color:red}")
		ctx.AddStyleSheet("k", ".a{color:blue}") // once per key
	})
	d := root.Get("lastChild")
	if d.Get("id").String() != "d" || d.Get("className").String() != "b" || d.Call("hasAttribute", "data-x").Bool() {
		t.Errorf("attributes/classes wrong: %s", d.Get("outerHTML").String())
	}
	if d.Get("style").Call("getPropertyValue", "color").String() != "red" || d.Get("style").Call("getPropertyValue", "--gap").String() != "4px" ||
		d.Get("style").Call("getPropertyValue", "width").String() != "" {
		t.Errorf("style wrong: %s", d.Get("style").Get("cssText").String())
	}
	if d.Get("textContent").String() != "hello" {
		t.Errorf("text: %q", d.Get("textContent").String())
	}
	svg := d.Get("lastChild")
	if svg.Get("namespaceURI").String() != changeset.SVGNamespace || svg.Get("localName").String() != "linearGradient" {
		t.Errorf("svg element: %s %s", svg.Get("namespaceURI").String(), svg.Get("localName").String())
	}
	in := root.Get("firstChild")
	if !in.Get("checked").Bool() {
		t.Error("checked property not set")
	}
	if n := document().Call("querySelectorAll", "style[data-oui-sheet=k]").Length(); n != 1 {
		t.Errorf("style sheet added %d times", n)
	}
	ctx.Remove(2) // the div
	if ctx.Err() != nil || root.Get("childNodes").Length() != 1 {
		t.Errorf("remove: %v, %d children", ctx.Err(), root.Get("childNodes").Length())
	}
}

// A value set before the options exist still selects its option once the set is complete.
func TestSelectValueBeforeOptions(t *testing.T) {
	root := container(t)
	ctx, host, err := browser.NewContext(root)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	ctx.Batch(func() {
		sel := ctx.CreateElement("select")
		ctx.SetProperty(sel, "value", "b")
		for _, v := range []string{"a", "b"} {
			o := ctx.CreateElement("option")
			ctx.SetAttribute(o, "value", v)
			ctx.Insert(sel, o, 0)
		}
		ctx.Insert(oneui.Root, sel, 0)
	})
	if got := root.Get("firstChild").Get("value").String(); got != "b" {
		t.Fatalf("select value %q, want b", got)
	}
}

// A malformed change is an error value, not a panic.
func TestRefusedChange(t *testing.T) {
	root := container(t)
	host, err := browser.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	err = host.Apply(changeset.ChangeSet{Version: 3, Sequence: 1, Changes: []changeset.Change{{Kind: changeset.SetText, Node: 99, Value: "x"}}})
	if err == nil {
		t.Fatal("a change for an unknown node was accepted")
	}
	if !errorsIs(err, changeset.ErrChangeSet) {
		t.Fatalf("error %v does not wrap ErrChangeSet", err)
	}
	err = host.Apply(changeset.ChangeSet{Version: 3, Sequence: 2, Changes: []changeset.Change{
		{Kind: changeset.CreateElement, Node: 2, Name: "not a tag"}}})
	if err == nil {
		t.Fatal("an invalid element name was accepted")
	}
	if _, err := browser.New(js.Undefined()); err == nil {
		t.Fatal("New accepted a value that is not a node")
	}
}

func errorsIs(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func TestQueries(t *testing.T) {
	root := container(t)
	ctx, host, err := browser.NewContext(root)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	var a, b, c, hid oneui.NodeID
	ctx.Batch(func() {
		mk := func(tag string, attrs ...string) oneui.NodeID {
			n := ctx.CreateElement(tag)
			for i := 0; i < len(attrs); i += 2 {
				ctx.SetAttribute(n, attrs[i], attrs[i+1])
			}
			ctx.Insert(oneui.Root, n, 0)
			return n
		}
		a = mk("input")
		b = mk("input", "tabindex", "1")
		mk("input", "disabled", "")
		c = mk("button")
		mk("a")
		hid = mk("input", "style", "display:none")
		d := mk("div", "inert", "")
		_ = d
	})
	tab, err := ctx.Tabbable(oneui.Root)
	if err != nil {
		t.Fatal(err)
	}
	want := []oneui.NodeID{b, a, c}
	if len(tab) != len(want) || tab[0] != want[0] || tab[1] != want[1] || tab[2] != want[2] {
		t.Errorf("tabbable %v, want %v (hidden %d)", tab, want, hid)
	}
	ctx.Focus(a)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if id, err := ctx.ActiveElement(); err != nil || id != a {
		t.Errorf("active %d %v, want %d", id, err, a)
	}
	if ok, err := ctx.Contains(oneui.Root, a); err != nil || !ok {
		t.Errorf("contains: %v %v", ok, err)
	}
	if r, ok, err := ctx.Rect(a); err != nil || !ok || r.Width <= 0 {
		t.Errorf("rect %v %v %v", r, ok, err)
	}
	if _, ok, _ := ctx.Rect(hid); ok {
		t.Error("an undisplayed element has a box")
	}
	if v, err := ctx.ViewportSize(); err != nil || v.Width <= 0 || v.Height <= 0 {
		t.Errorf("viewport %v %v", v, err)
	}
	if m, ok, err := ctx.ScrollMetrics(a); err != nil || !ok || m.ClientWidth <= 0 {
		t.Errorf("metrics %v %v %v", m, ok, err)
	}
}

func TestScheduler(t *testing.T) {
	var s browser.Scheduler
	done := make(chan struct{})
	start := time.Now()
	s.Schedule(20*time.Millisecond, func() { close(done) })
	cancelled := false
	cancel := s.Schedule(5*time.Millisecond, func() { cancelled = true })
	if !cancel.Stop() || cancel.Stop() { // safe twice, true only the first time
		t.Error("Stop results")
	}
	<-done
	if time.Since(start) < 15*time.Millisecond {
		t.Error("the timer fired early")
	}
	if cancelled {
		t.Error("a cancelled timer fired")
	}
}

// A component defined as a custom element mounts where the element appears and unmounts when it goes.
func TestDefine(t *testing.T) {
	var made, observed []string
	err := browser.Define("x-count", func() oneui.Component { return &counter{} },
		browser.WithAttributes([]string{"start"}, func(c oneui.Component, name, value string) {
			observed = append(observed, name+"="+value)
			if n, err := strconv.Atoi(value); err == nil {
				c.(*counter).count = n
			}
		}))
	if err != nil {
		t.Fatal(err)
	}
	_ = made
	if err := browser.Define("x-count", func() oneui.Component { return &counter{} }); err == nil {
		t.Error("defining a tag twice succeeded")
	}
	if err := browser.Define("nohyphen", func() oneui.Component { return &counter{} }); err == nil {
		t.Error("an invalid tag name was accepted")
	}
	// Parsed from markup: the element is upgraded and its component built with the attribute set first.
	host := container(t)
	host.Set("innerHTML", `<p>before</p><x-count start="7"></x-count><p>after</p>`)
	el := host.Call("querySelector", "x-count")
	if got := el.Get("textContent").String(); got != "Clicked 7 times" {
		t.Fatalf("upgraded element shows %q", got)
	}
	el.Get("firstChild").Call("click")
	if got := el.Get("textContent").String(); got != "Clicked 8 times" {
		t.Fatalf("after click %q", got)
	}
	// A later attribute change reaches the component.
	el.Call("setAttribute", "start", "100")
	if len(observed) != 2 || observed[1] != "start=100" {
		t.Errorf("observed %v", observed)
	}
	// Created from script and connected later.
	e2 := document().Call("createElement", "x-count")
	if e2.Get("childNodes").Length() != 0 {
		t.Error("built before being connected")
	}
	host.Call("appendChild", e2)
	if e2.Get("textContent").String() != "Clicked 0 times" {
		t.Errorf("connected element shows %q", e2.Get("textContent").String())
	}
	// Disconnected: unmounted and emptied; connected again: built afresh.
	e2.Call("remove")
	if e2.Get("childNodes").Length() != 0 {
		t.Error("not unmounted when removed")
	}
	host.Call("appendChild", e2)
	if e2.Get("textContent").String() != "Clicked 0 times" {
		t.Error("not rebuilt when connected again")
	}
}

func TestDefineShadowRoot(t *testing.T) {
	if err := browser.Define("x-shadow", func() oneui.Component { return &counter{} }, browser.WithShadowRoot()); err != nil {
		t.Fatal(err)
	}
	host := container(t)
	el := document().Call("createElement", "x-shadow")
	host.Call("appendChild", el)
	sr := el.Get("shadowRoot")
	if !sr.Truthy() || sr.Get("textContent").String() != "Clicked 0 times" || el.Get("childNodes").Length() != 0 {
		t.Fatalf("shadow root content %q", sr.Get("textContent").String())
	}
}

func BenchmarkApplyText(b *testing.B) {
	root := container(b)
	ctx, host, err := browser.NewContext(root)
	if err != nil {
		b.Fatal(err)
	}
	defer host.Close()
	const n = 100
	nodes := make([]oneui.NodeID, n)
	ctx.Batch(func() {
		for i := range nodes {
			p := ctx.CreateElement("p")
			nodes[i] = ctx.CreateText("x")
			ctx.Insert(p, nodes[i], 0)
			ctx.Insert(oneui.Root, p, 0)
		}
	})
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		v := strconv.Itoa(i)
		ctx.Batch(func() {
			for _, nd := range nodes {
				ctx.SetText(nd, v)
			}
		})
	}
}

func BenchmarkApplyOneChange(b *testing.B) {
	root := container(b)
	ctx, host, err := browser.NewContext(root)
	if err != nil {
		b.Fatal(err)
	}
	defer host.Close()
	var txt oneui.NodeID
	ctx.Batch(func() {
		p := ctx.CreateElement("p")
		txt = ctx.CreateText("x")
		ctx.Insert(p, txt, 0)
		ctx.Insert(oneui.Root, p, 0)
	})
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		ctx.SetText(txt, strconv.Itoa(i))
	}
}

func BenchmarkMountList(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		root := container(b)
		ctx, host, err := browser.NewContext(root)
		if err != nil {
			b.Fatal(err)
		}
		ctx.Batch(func() {
			ul := ctx.CreateElement("ul")
			for i := 0; i < 100; i++ {
				li := ctx.CreateElement("li")
				ctx.SetAttribute(li, "class", "item")
				ctx.Insert(li, ctx.CreateText("row "+strconv.Itoa(i)), 0)
				ctx.Insert(ul, li, 0)
			}
			ctx.Insert(oneui.Root, ul, 0)
		})
		host.Close()
		root.Call("remove")
	}
}

func BenchmarkClickToUpdate(b *testing.B) {
	root := container(b)
	c := &counter{}
	app, err := browser.Mount(root, c)
	if err != nil {
		b.Fatal(err)
	}
	defer app.Unmount()
	btn := root.Get("firstChild")
	ev := js.Global().Get("MouseEvent").New("click", map[string]any{"bubbles": true})
	b.ReportAllocs()
	for b.Loop() {
		btn.Call("dispatchEvent", ev)
	}
}

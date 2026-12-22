# oneui: guide

A pure-Go component model. A component is an HTML template, optional scoped CSS and a Go struct; `oneui generate` compiles it into plain Go that updates only the nodes bound to changed state, and emits a backend-neutral change-set stream. Includes a reference DOM with selector and accessibility queries, an engine-free retained UI tree, and a browser backend for `GOOS=js GOARCH=wasm`.

Licence: MIT OR Apache-2.0.

## Quick start

A component is a template next to a Go struct. `Hello.html`:

```html
<button on:click="Increment">Clicked {Count} times</button>
```

`main.go`:

```go
package main

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

import (
	"os"

	"recursiveai.org/go/oneui"
)

type Hello struct {
	oneui.Base
	Count int `oneui:"state"`
}

func (h *Hello) Increment() { h.SetCount(h.Count + 1) }

func main() {
	h := &Hello{}
	h.Increment()
	oneui.RenderHTML(os.Stdout, h)
}
```

```sh
go mod init example.com/hello
go get recursiveai.org/go/oneui@latest
go generate ./...
go run .
# <button>Clicked 1 times</button>
```

`go generate` writes `Hello_oneui.go` with `SetCount` and the code that updates only the button's text when `Count` changes. The same component runs in a test (below), in the browser and in any backend that applies change sets.

## State and generated code

A field tagged `oneui:"state"` gets two generated methods: `SetX` replaces the value (and updates the bound nodes only when it changed, for types Go can compare; for slices, maps and structs holding them it always updates) and `NotifyXChanged` tells the component the value was changed in place. Generated files call the support package `rt`, which is versioned with the generator and is outside the compatibility promise: regenerate after upgrading. A generated file built against another runtime version stops at start-up with a message that says so.

## Typed custom elements

A custom element in a template (`<x-player>`) is unchecked until a Go struct describes it. Mark the struct with `//oneui:element x-player`, give it a field per property and a `oneui.Signal[T]` per event, and `oneui generate` checks the element's properties and their types (`OUI0081`, `OUI0083`), its events (`OUI0082`) and its slots (`OUI0084`, a warning). A property reaches the host as a `SetProperty` change that names its type, so a script sets `false` or `3` rather than the text; `ref` gives a `oneui.ProxyRef[PlayerProxy]` with the element's typed proxy, which a host supplies (`oneui.ElementProxyHost`) and raises events on. The package documentation of `oneui` has the declaration; `examples/proxy` is a runnable one.

A template callback can call the generated setters: `OnPick="{func(v string) { SetName(v) }}"`.

## Passing attributes through a component

A component that wraps one element can hand the attributes of its tag to that element:

```html
<button class="btn {Variant}" forward-attrs on:click="Pressed"><slot /></button>
```

```html
<Button Variant="primary" id="save" class="wide" aria-label="Save" on:click="Save" />
```

The caller's expressions read the caller's state, and its handlers run beside the component's.

- A name the caller writes (an attribute, a style property, `bind:value` or `bind:checked`) belongs to the caller for as long as the element lives: the component's own binding of that name stops writing, also while the caller's value is false or empty.
- Classes are each side's own. Either side adds and removes only the classes it wrote, so a class both set stays until both have dropped it.
- A name that is a parameter of the component stays a parameter. One that differs from a parameter only in case (`disabled` for `Disabled`) is `OUI0089`.
- One element per component takes the marker, and not a row of an `each` block (`OUI0088`).

## Stylesheets

A component's `.css` file, a `style` attribute and a `style:` directive are checked when the component is generated: property names, values, selectors and at-rules. [css.md](css.md) says what is accepted.

## Strict mode

Newer releases check more than older ones. So that upgrading does not break a build, a new check on something an earlier release accepted is a warning. `oneui generate -strict` makes those warnings errors; use it in new projects:

```go
//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate -strict
```

An `.html` file with no component of its name is not a template. `oneui generate -strict-templates` reports it as `OUI0001` instead, to catch a misspelt name.

## Window and document

`<window on:keydown="Shortcut" />` and `<document on:visibilitychange="{Hidden = e.Hidden}" />` listen wherever focus is. They create no node, and inside `<template if>` they listen only while the block shows.

## Lists

`each` rows are kept by `key`, which must differ between rows: a duplicate is reported to the context (`oneui.ErrDuplicateKey`) and the list keeps what it showed. To scroll to an item, hold pointers, bind each row's reference (`<li ref="{m.Box}">`) and call `m.Box.ScrollIntoView`; `on:scroll` on the list reports scrolling. `examples/feed` shows both.

## Testing a component

`oneui/oneuitest` mounts a component in the reference document, with a manual clock:

```go
page := oneuitest.Mount(t, &counter.Counter{})
page.Click("button")
if got := page.Text("button"); got != "Clicked 1 times" {
	t.Fatal(got)
}
```

## Rendering to HTML

Every generated component has `RenderHTML(w io.Writer) error`, and `oneui.RenderHTML(w, c)` does the same for any `oneui.Component`: the markup for the current state, written without creating nodes, for first paint or server-side rendering. Read "RenderHTML or mount?" on `oneui.HTMLRenderer` first: a child shows its default state, nothing a user typed is in the markup, no lifecycle callbacks run, stylesheets and listeners are not emitted, and mounting over the markup is not supported (no hydration). Bound values are written as the HTML attribute with the same meaning (`value`, `checked`).

## In the browser

`recursiveai.org/go/oneui/browser` (`GOOS=js GOARCH=wasm`) applies change sets to the page's real DOM, routes DOM events back to your handlers and registers components as custom elements:

```go
func main() {
	browser.Define("x-counter", func() oneui.Component { return &counter.Counter{} })
	select {} // the page drives the program from here on
}
```

`examples/browser` builds and runs it (`./build.sh`, then serve the folder). The browser package's tests (`browser/host_js_test.go`) run in a real page: build the test binary with `GOOS=js GOARCH=wasm go test -c ./browser` and host it, with Go's `wasm_exec.js`, in a headless browser.

## Correctness

- **Conformance:** oneui passes a language-neutral conformance suite shared with the C# implementation, with no deviations: template compilation and diagnostics (533 cases), change-set streams (226), document and accessibility queries (199), hot reload (43) and the retained UI tree (644).
- **Fuzzing:** 13 fuzz targets cover the template parser and compiler, CSS parsing (style sheets, lengths, colours, easing), the change-set decoders and applying change sets, event decoding, HTML rendering and the grapheme breaker.
- **Pure Go:** no cgo, no `unsafe`, no `os/exec` or `net/http` in the library, and `go.mod` requires nothing.

# oneui

A pure-Go component model. A component is an HTML template, optional scoped CSS and a Go struct; `oneui generate` compiles it into plain Go that updates only the nodes bound to changed state, and emits a backend-neutral change-set stream. Includes a reference DOM with selector and accessibility queries, an engine-free retained UI tree, and a browser backend for `GOOS=js GOARCH=wasm`.

Licence: MIT OR Apache-2.0.

## In the browser

`recursiveai.org/go/oneui/browser` (`GOOS=js GOARCH=wasm`) applies change sets to the page's real DOM, routes DOM events back to your handlers and registers components as custom elements:

```go
func main() {
	browser.Define("x-counter", func() oneui.Component { return &counter.Counter{} })
	select {} // the page drives the program from here on
}
```

`examples/browser` builds and runs it (`./build.sh`, then serve the folder). Browser tests run in headless Chrome through the conformance kit's rig (`rigs/browser/wasmtest.py`); see `browser/host_js_test.go`.

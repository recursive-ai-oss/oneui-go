# oneui

[Website](https://recursiveai.org/oneui/) · [Docs](https://recursiveai.org/oneui/go/docs/) · [Cookbook](https://recursiveai.org/oneui/go/cookbook/)

**Components for Go from an HTML template and a struct, compiled to code that updates only what changed.** `oneui generate`
turns a template into plain Go that rewrites just the nodes bound to the state you changed, and emits the result as a stream
of change sets any backend can apply: the browser (`GOOS=js GOARCH=wasm`), a test, a native UI. Rendering a 1,000-row list to
HTML takes 28 microseconds, about 19 times faster than templ.

`Hello.html`:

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

// SetCount is generated from the `oneui:"state"` tag: it stores the value and
// updates only the nodes that show Count.
func (h *Hello) Increment() { h.SetCount(h.Count + 1) }

func main() {
	h := &Hello{}
	h.Increment()
	oneui.RenderHTML(os.Stdout, h) // <button>Clicked 1 times</button>
}
```

```
go get recursiveai.org/go/oneui@latest
go generate ./... && go run .
```

The same component is the tested [`examples/hello`](examples/hello). Go 1.24 or newer.

## Why oneui

- **Mistakes fail the build.** The template is checked against your struct, with `file:line:col` errors.
- **Fine-grained updates.** Generated code creates the nodes once and, on a change, touches only the nodes that read the
  changed field. No virtual DOM diffing.
- **One component, every target.** The same component renders to HTML on a server, runs in the browser, and tests in plain
  `go test` against a reference DOM with selector and accessibility queries.
- **Fast.** On a 1,000-row list: 28.3 us to render to HTML against templ's 537 us and go-app's 1.11 ms; one row updates in
  13.9 us as a change set ([all rows](docs/performance.md)).
- **Pure Go.** No cgo, no `unsafe`, and `go.mod` requires nothing.

## More

- [Guide](docs/guide.md): state, typed custom elements, testing, rendering to HTML, the browser backend, correctness
- [Performance](docs/performance.md)
- API reference: `go doc recursiveai.org/go/oneui` and [pkg.go.dev](https://pkg.go.dev/recursiveai.org/go/oneui)

## Licence

MIT OR Apache-2.0.

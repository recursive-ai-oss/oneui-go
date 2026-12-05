# oneui

A pure-Go component model. A component is an HTML template, optional scoped CSS and a Go struct; `oneui generate` compiles it into plain Go that updates only the nodes bound to changed state, and emits a backend-neutral change-set stream. Includes a reference DOM with selector and accessibility queries, an engine-free retained UI tree, and a browser backend for `GOOS=js GOARCH=wasm`.

Licence: MIT OR Apache-2.0.

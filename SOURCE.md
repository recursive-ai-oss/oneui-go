# Sources

- `examples/browser/wasm_exec.js` is not committed. `examples/browser/build.sh` copies it from the Go release that builds the example (`$(go env GOROOT)/lib/wasm/wasm_exec.js`, BSD-3-Clause, Copyright The Go Authors) and it is used unmodified; it must come from the same release as the compiler.
- `browser/oneui-browser.js` is written for this module; it implements change-set protocol 5 (see `changeset`; it also reads versions 1 to 4) against the DOM Standard and the HTML Standard (custom elements, focus, `moveBefore`).
- `internal/cssvalue/table_gen.go` holds the value definitions of CSS properties, types and functions. `internal/cssvalue/gen.go` generates it from `ed/css.json` of [w3c/webref](https://github.com/w3c/webref) (branch `curated`, commit `24b62094d6a59346be0ee53777177a0678eefe6f` of 2026-12-22, SHA-256 `5349d2865a963d5231ce5205f83b68c1ba5703e4a7f2ed86dfd4960b8a71ba53`), which is not committed. webref is MIT licensed:

```
MIT License

Copyright (c) 2020 World Wide Web Consortium

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

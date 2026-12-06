# Sources

- `examples/browser/wasm_exec.js` is not committed. `examples/browser/build.sh` copies it from the Go release that builds the example (`$(go env GOROOT)/lib/wasm/wasm_exec.js`, BSD-3-Clause, Copyright The Go Authors) and it is used unmodified; it must come from the same release as the compiler.
- `browser/oneui-browser.js` is written for this module; it implements change-set protocol 4 (see `changeset`; it also reads versions 1 to 3) against the DOM Standard and the HTML Standard (custom elements, focus, `moveBefore`).

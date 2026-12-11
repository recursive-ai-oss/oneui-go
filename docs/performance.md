# oneui: performance

## Speed

A 1,000-row list against templ and go-app, each checked to produce the same markup first (`bench/METHOD.md`, `bench/RESULTS.md`; AMD Ryzen 9 7950X3D, Go 1.26, six counts):

| | oneui | templ | go-app |
|---|---:|---:|---:|
| Render to HTML | 28.3 µs | 537 µs | 1.11 ms |
| Update one row, live (change set) | 13.9 µs | — | — |
| Update one row, server re-render | 29.1 µs | 471 µs | 1.08 ms |
| Update all rows, server re-render | 29.5 µs | 500 µs | 1.18 ms |

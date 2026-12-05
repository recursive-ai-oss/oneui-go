# Results

Method and what each row measures: `METHOD.md`. Numbers are from `./run.sh` (three counts of each benchmark, `benchstat` below). With three samples `benchstat` cannot print confidence intervals (it needs six); the spread of the three counts is in `bench.txt` form below the tables.

## Correctness

`TestOutputsAgree` passed before timing on the same machine: oneui, templ and go-app produce the same normalised markup for the initial 1,000 rows, after one row changed and after every row changed. The check fails when an implementation is changed (a misspelled class in the go-app version fails at the first step).

## Machine

```
go: go version go1.26.8 linux/amd64
cpu: AMD Ryzen 9 7950X3D 16-Core Processor
logical cores: 24
governor: powersave
kernel: Linux 7.0.0-38-generic
== before 2026-12-05T07:01:27Z
loadavg: 1.13 1.75 2.07 1/2132 2528746
running tasks: 1
== during 2026-12-05T07:01:40Z
loadavg: 7.19 3.07 2.50 3/2149 2534403
running tasks: 1
== during 2026-12-05T07:01:45Z
loadavg: 7.25 3.15 2.53 6/2157 2534452
running tasks: 1
== during 2026-12-05T07:01:50Z
loadavg: 7.39 3.25 2.56 3/2149 2534461
running tasks: 1
== during 2026-12-05T07:01:55Z
loadavg: 6.88 3.21 2.55 8/2165 2534517
running tasks: 1
== during 2026-12-05T07:02:00Z
loadavg: 7.05 3.31 2.59 4/2166 2534539
running tasks: 1
== during 2026-12-05T07:02:05Z
loadavg: 6.73 3.30 2.59 9/2171 2534550
running tasks: 1
== during 2026-12-05T07:02:10Z
loadavg: 6.91 3.39 2.62 12/2177 2534564
running tasks: 1
== during 2026-12-05T07:02:15Z
loadavg: 7.16 3.50 2.66 8/2177 2534570
running tasks: 1
== during 2026-12-05T07:02:20Z
loadavg: 7.31 3.60 2.70 6/2177 2534578
running tasks: 1
== during 2026-12-05T07:02:25Z
loadavg: 7.36 3.67 2.73 2/2172 2534584
running tasks: 1
== during 2026-12-05T07:02:30Z
loadavg: 6.85 3.62 2.72 10/2180 2534623
running tasks: 1
== during 2026-12-05T07:02:35Z
loadavg: 6.38 3.58 2.71 3/2180 2534634
running tasks: 1
== during 2026-12-05T07:02:40Z
loadavg: 6.11 3.57 2.71 3/2180 2534642
running tasks: 1
== during 2026-12-05T07:02:46Z
loadavg: 5.70 3.53 2.70 2/2180 2534648
running tasks: 1
== during 2026-12-05T07:02:51Z
loadavg: 5.40 3.50 2.70 7/2179 2534656
running tasks: 1
== during 2026-12-05T07:02:56Z
loadavg: 5.29 3.51 2.70 2/2179 2534663
running tasks: 1
== during 2026-12-05T07:03:01Z
loadavg: 4.95 3.47 2.70 3/2179 2534671
running tasks: 1
== during 2026-12-05T07:03:06Z
loadavg: 4.79 3.46 2.70 9/2179 2534691
running tasks: 1
== after 2026-12-05T07:03:07Z
loadavg: 5.13 3.55 2.73 1/2147 2534723
running tasks: 1```

One benchmark process at a time. The load average during the run is the benchmark's own garbage collector and test threads (the machine was at 1.1 before and 5.1 after).

## Tables

```
goos: linux
goarch: amd64
pkg: recursiveai.org/go/oneuibench
cpu: AMD Ryzen 9 7950X3D 16-Core Processor          
                                    │  bench.txt   │
                                    │    sec/op    │
Render/oneui-changeset-24             1.584m ± ∞ ¹
Render/oneui-dom-24                   3.542m ± ∞ ¹
Render/oneui-dom-html-24              4.319m ± ∞ ¹
Render/oneui-changeset-warm-24        896.9µ ± ∞ ¹
Render/oneui-dom-warm-24              1.695m ± ∞ ¹
Render/templ-24                       537.9µ ± ∞ ¹
Render/goapp-tree-24                  1.154m ± ∞ ¹
Render/goapp-html-24                  1.334m ± ∞ ¹
UpdateOne/oneui-changeset-24          154.7µ ± ∞ ¹
UpdateOne/oneui-dom-24                152.1µ ± ∞ ¹
UpdateOne/templ-24                    614.5µ ± ∞ ¹
UpdateOne/goapp-rerender-24           1.551m ± ∞ ¹
UpdateAll/oneui-changeset-24          218.6µ ± ∞ ¹
UpdateAll/oneui-dom-24                239.5µ ± ∞ ¹
UpdateAll/templ-24                    625.5µ ± ∞ ¹
UpdateAll/goapp-rerender-24           1.515m ± ∞ ¹
Generate/oneui/sections=1-24          392.2µ ± ∞ ¹
Generate/templ/sections=1-24          593.4µ ± ∞ ¹
Generate/templ-nofmt/sections=1-24    135.7µ ± ∞ ¹
Generate/oneui/sections=5-24          1.543m ± ∞ ¹
Generate/templ/sections=5-24          2.631m ± ∞ ¹
Generate/templ-nofmt/sections=5-24    546.3µ ± ∞ ¹
Generate/oneui/sections=20-24         5.589m ± ∞ ¹
Generate/templ/sections=20-24         10.45m ± ∞ ¹
Generate/templ-nofmt/sections=20-24   2.113m ± ∞ ¹
geomean                               952.1µ
¹ need >= 6 samples for confidence interval at level 0.95

                                    │   bench.txt   │
                                    │     B/op      │
Render/oneui-changeset-24             4.643Mi ± ∞ ¹
Render/oneui-dom-24                   6.814Mi ± ∞ ¹
Render/oneui-dom-html-24              7.236Mi ± ∞ ¹
Render/oneui-changeset-warm-24        1.014Mi ± ∞ ¹
Render/oneui-dom-warm-24              2.885Mi ± ∞ ¹
Render/templ-24                       391.3Ki ± ∞ ¹
Render/goapp-tree-24                  1.618Mi ± ∞ ¹
Render/goapp-html-24                  2.039Mi ± ∞ ¹
UpdateOne/oneui-changeset-24          140.0Ki ± ∞ ¹
UpdateOne/oneui-dom-24                140.1Ki ± ∞ ¹
UpdateOne/templ-24                    391.3Ki ± ∞ ¹
UpdateOne/goapp-rerender-24           2.039Mi ± ∞ ¹
UpdateAll/oneui-changeset-24          250.6Ki ± ∞ ¹
UpdateAll/oneui-dom-24                346.8Ki ± ∞ ¹
UpdateAll/templ-24                    395.1Ki ± ∞ ¹
UpdateAll/goapp-rerender-24           2.049Mi ± ∞ ¹
Generate/oneui/sections=1-24          170.7Ki ± ∞ ¹
Generate/templ/sections=1-24          201.3Ki ± ∞ ¹
Generate/templ-nofmt/sections=1-24    106.7Ki ± ∞ ¹
Generate/oneui/sections=5-24          628.4Ki ± ∞ ¹
Generate/templ/sections=5-24          820.9Ki ± ∞ ¹
Generate/templ-nofmt/sections=5-24    404.3Ki ± ∞ ¹
Generate/oneui/sections=20-24         2.465Mi ± ∞ ¹
Generate/templ/sections=20-24         4.279Mi ± ∞ ¹
Generate/templ-nofmt/sections=20-24   1.500Mi ± ∞ ¹
geomean                               846.0Ki
¹ need >= 6 samples for confidence interval at level 0.95

                                    │  bench.txt   │
                                    │  allocs/op   │
Render/oneui-changeset-24             27.58k ± ∞ ¹
Render/oneui-dom-24                   39.98k ± ∞ ¹
Render/oneui-dom-html-24              42.34k ± ∞ ¹
Render/oneui-changeset-warm-24        25.62k ± ∞ ¹
Render/oneui-dom-warm-24              37.96k ± ∞ ¹
Render/templ-24                       13.13k ± ∞ ¹
Render/goapp-tree-24                  23.91k ± ∞ ¹
Render/goapp-html-24                  25.63k ± ∞ ¹
UpdateOne/oneui-changeset-24          3.822k ± ∞ ¹
UpdateOne/oneui-dom-24                3.824k ± ∞ ¹
UpdateOne/templ-24                    13.13k ± ∞ ¹
UpdateOne/goapp-rerender-24           25.63k ± ∞ ¹
UpdateAll/oneui-changeset-24          3.838k ± ∞ ¹
UpdateAll/oneui-dom-24                3.841k ± ∞ ¹
UpdateAll/templ-24                    13.30k ± ∞ ¹
UpdateAll/goapp-rerender-24           25.96k ± ∞ ¹
Generate/oneui/sections=1-24          3.468k ± ∞ ¹
Generate/templ/sections=1-24          3.696k ± ∞ ¹
Generate/templ-nofmt/sections=1-24    1.432k ± ∞ ¹
Generate/oneui/sections=5-24          12.91k ± ∞ ¹
Generate/templ/sections=5-24          14.97k ± ∞ ¹
Generate/templ-nofmt/sections=5-24    5.785k ± ∞ ¹
Generate/oneui/sections=20-24         48.45k ± ∞ ¹
Generate/templ/sections=20-24         57.49k ± ∞ ¹
Generate/templ-nofmt/sections=20-24   22.34k ± ∞ ¹
geomean                               13.27k
¹ need >= 6 samples for confidence interval at level 0.95

                             │   bench.txt   │
                             │   out-B/op    │
Render/oneui-dom-html-24       77.51Ki ± ∞ ¹
Render/templ-24                77.51Ki ± ∞ ¹
Render/goapp-html-24           93.14Ki ± ∞ ¹
UpdateOne/oneui-changeset-24     0.000 ± ∞ ¹
UpdateOne/oneui-dom-24           0.000 ± ∞ ¹
UpdateOne/templ-24             77.51Ki ± ∞ ¹
UpdateOne/goapp-rerender-24    93.14Ki ± ∞ ¹
UpdateAll/oneui-changeset-24   2.604Ki ± ∞ ¹
UpdateAll/oneui-dom-24         2.604Ki ± ∞ ¹
UpdateAll/templ-24             80.76Ki ± ∞ ¹
UpdateAll/goapp-rerender-24    96.39Ki ± ∞ ¹
geomean                                    ²
¹ need >= 6 samples for confidence interval at level 0.95
² summaries must be >0 to compute geomean
```

`out-B/op` is the size of what a client receives per operation. For oneui's update rows it is the binary change set: 17 bytes for one changed row and 19 KB for every row changed (a later run with the corrected measurement; the table above shows 0 for one row because its first measurement changed nothing). templ and go-app send their whole markup.

## Reading the rows

- **Update (b, c): oneui is 4 times faster than templ's re-render for one row and about 2.8 times for every row**, and sends about 4,500 times fewer bytes for one row. go-app's render function alone is 7 to 10 times slower than oneui's update (its real update runs only in a browser; see METHOD.md).
- **Generate (d): oneui is faster than templ with its gofmt step** (1.5 times at one section, 1.9 times at twenty) and does more checking. templ without gofmt is 2.6 times faster than oneui.
- **Render (a): oneui is behind templ.** Mounting 1,000 rows into the reference document and serialising it takes 4.3 ms against templ's 0.54 ms (8 times); the change set alone takes 1.6 ms cold and 0.9 ms warm (3 and 1.7 times). It is ahead of go-app only when the work is compared warm without the document (0.9 ms against 1.15 ms for building go-app's tree). Where the time goes: the mount creates the retained nodes that later updates patch, about 25 allocations per row, 4.6 MB of allocation per cold mount against templ's 0.39 MB. In the profile the append of recorded changes (`Context.record`) is 62% of the bytes, because a new context grows its change buffers from empty; the warm rows show the cost without that growth.
- **Update scales with the list, not the change.** One changed row in 1,000 costs 0.15 ms and 3.8k allocations: the keyed block re-evaluates every row's bindings (per row a `Scope.Nodes` slice and two integer-to-string conversions in the profile). Skipping unchanged rows would cut it; it is left as a follow-up.

## After the render and update changes (indicative)

The library changed after the first group above: change buffers swap instead of copying, each row and each binding takes one allocation, an each block skips the rows whose item (a value type) and index did not change, a list whose keys did not change skips the reconcile, and the reference document keeps nodes in a dense table. The tables compare the library before and after (`old` and `new`) on one 4-core heavy lease (not a bench lease: the machine also runs other work and its jobs run at low priority, so absolute times are noisier and slower than the table above; the ratio between `old` and `new` and between libraries in the same run is what counts). Two rounds of three counts, interleaved old and new. Indicative, not publishable.

```
                              │      old      │                 new                 │
                              │    sec/op     │    sec/op     vs base               │
Render/oneui-changeset-4        2153.3µ ± 25%   857.7µ ± 16%  -60.17% (p=0.002 n=6)
Render/oneui-dom-4               3.993m ± 11%   2.346m ± 13%  -41.24% (p=0.002 n=6)
Render/oneui-dom-html-4          5.317m ± 21%   3.450m ±  6%  -35.11% (p=0.002 n=6)
Render/oneui-changeset-warm-4   1085.5µ ± 18%   728.9µ ± 14%  -32.85% (p=0.002 n=6)
Render/oneui-dom-warm-4          2.026m ±  9%   1.544m ± 16%  -23.75% (p=0.002 n=6)
Render/templ-4                   802.9µ ± 14%   644.0µ ± 15%  -19.80% (p=0.026 n=6)
Render/goapp-tree-4              1.111m ±  5%   1.010m ± 22%        ~ (p=0.065 n=6)
Render/goapp-html-4              1.580m ± 29%   1.610m ± 16%        ~ (p=0.699 n=6)
UpdateOne/oneui-changeset-4     194.05µ ± 16%   19.62µ ± 12%  -89.89% (p=0.002 n=6)
UpdateOne/oneui-dom-4           172.78µ ± 13%   21.24µ ±  9%  -87.71% (p=0.002 n=6)
UpdateOne/templ-4                658.3µ ± 16%   754.1µ ± 12%        ~ (p=0.065 n=6)
UpdateOne/goapp-rerender-4       1.598m ± 26%   1.646m ± 16%        ~ (p=0.937 n=6)
UpdateAll/oneui-changeset-4      263.2µ ±  7%   157.6µ ± 10%  -40.10% (p=0.002 n=6)
UpdateAll/oneui-dom-4            307.2µ ±  6%   183.1µ ± 28%  -40.40% (p=0.002 n=6)
UpdateAll/templ-4                679.4µ ±  7%   807.3µ ± 30%        ~ (p=0.394 n=6)
UpdateAll/goapp-rerender-4       1.556m ± 15%   1.909m ± 23%        ~ (p=0.093 n=6)
geomean                          948.2µ         585.0µ        -38.30%
```

Allocations per operation, `old` to `new`: render 27.6k to 14.8k change-set only (templ 13.1k), update one row 3,822 to 7, update every row 3,839 to 2,823.

- **Update one row:** 194 µs to 19.6 µs (10 times), 38 times faster than templ's re-render in the same run, 17 bytes to the client.
- **Update every row:** 263 µs to 158 µs, 5 times faster than templ.
- **Render, component work (`oneui-changeset-warm`, a long-lived context):** 1.09 ms to 0.73 ms, 1.1 times templ in the same run. Cold (new context each time) 2.15 ms to 0.86 ms, 1.3 times templ.
- **Render to HTML through the reference document:** 5.3 ms to 3.5 ms, still 5.4 times templ.

## Render to HTML (indicative)

`oneui generate` now also writes `RenderHTML`, a string renderer that creates no nodes and no change set; a differential test holds it byte-identical to the reference document after a mount. Same 4-core lease type as above (jobs on a low-priority node, six counts, indicative, not publishable). Correctness check (`TestOutputsAgree`, which now also compares `RenderHTML` with the mounted document) passed first.

| Row (1,000 rows) | oneui | templ | go-app |
|---|---|---|---|
| Render to HTML | `oneui-html` 29 µs, 11 allocs | 512 µs, 13.1k allocs | `goapp-html` 1.39 ms, 25.6k allocs |
| Server-side re-render, one row changed | `oneui-html-rerender` 30 µs | 1.09 ms | 1.76 ms (render function only) |
| Server-side re-render, every row changed | 33 µs | 626 µs | 2.02 ms |
| Live update, one row (change set) | 16 µs, 17 B to the client | no live update | wasm only |
| Live update, every row (change set) | 135 µs, 18.7 KB | no live update | wasm only |
| Mount to change set, cold | `oneui-changeset` 904 µs | not a job templ does | `goapp-tree` 944 µs |
| Mount to change set, warm context | 655 µs | | |

The three libraries write the same 77.5 KB of markup (go-app 93 KB: it writes more attributes). `oneui-html` is 17 times faster than templ and 47 times faster than go-app's HTML. Mounting is the work templ does not do; it is level with go-app's tree build.

## Fuzz

Targets run with `bench/fuzz.sh` on 4-core heavy leases, 4 workers per target. 0 crashers in any. `FuzzRenderHTML` is a differential target: random text, class and style inputs through `RenderHTML` against a mount.

| Job | Targets | Time each |
|---|---|---|
| `j_94m8jfg2ng` | FuzzParse, FuzzParseCSS, FuzzDecodeBinary, FuzzDecodeJSON | 90 s |
| `j_k1b86kb7qf` | FuzzCompile, FuzzApply, FuzzDecodeEvent, FuzzStyleSheetRule, FuzzParseLength, FuzzParseEasing, FuzzHex, FuzzGraphemeBreaks, FuzzRenderHTML | 48 s |

# Results

Method and what each row measures: `METHOD.md`. These are the numbers of one `class: bench` lease (the whole machine, alone), measured on commit `dea798c`. Each group ran as its own job, six counts, and `benchstat` over all of them follows. The correctness check (`TestOutputsAgree`) passed first in every job.

## Machine

```
go: go version go1.26.8 linux/amd64
cpu: AMD Ryzen 9 7950X3D 16-Core Processor
logical cores: 24
governor: powersave
kernel: Linux 7.0.0-38-generic
== before 2026-12-05T10:27:07Z
loadavg: 0.67 1.38 3.74 1/2184 3422242
running tasks: 1
```

Load recorded before each group, every five seconds during it, and after:

| Group | Before | During | After |
|---|---|---|---|
| render | 2026-12-05T10:27:07Z load 0.67 1.38 3.74 | 14 samples, max 1-min load 1.43 | 2026-12-05T10:28:28Z load 1.35 1.45 3.57 |
| updateone | 2026-12-05T10:28:37Z load 1.30 1.44 3.54 | 7 samples, max 1-min load 1.54 | 2026-12-05T10:29:13Z load 1.54 1.47 3.47 |
| updateall | 2026-12-05T10:29:20Z load 1.46 1.45 3.44 | 6 samples, max 1-min load 1.43 | 2026-12-05T10:29:54Z load 1.97 1.55 3.40 |
| generate | 2026-12-05T10:29:58Z load 1.97 1.55 3.40 | 12 samples, max 1-min load 2.23 | 2026-12-05T10:31:02Z load 1.67 1.57 3.28 |

The load during a group is the benchmark's own test and garbage-collector threads; it was 0.7 to 2.0 on a 24-thread machine before, between and after the groups.

## The rows

Time per operation, median of six counts (± is benchstat's spread), for 1,000 rows. `out` is the size of what a client receives.

| Row | oneui | templ | go-app |
|---|---|---|---|
| (a) Render to HTML | **28.3 µs**, 10 allocs, 77.5 KB | 537 µs, 13.1k allocs, 77.5 KB | 1.11 ms, 25.6k allocs, 93 KB |
| (a) Mount to change set, cold | 736 µs, 14.8k allocs | not a job templ does | tree build 687 µs, 23.9k allocs |
| (a) Mount to change set, warm context | 575 µs, 12.8k allocs | | |
| (b) Update one row, live (change set) | **13.9 µs**, 7 allocs, 17 B | no live update | wasm only |
| (b) Update one row, server-side re-render | **29.1 µs**, 10 allocs | 471 µs | 1.08 ms (render function only) |
| (c) Update every row, live | **112 µs**, 18.7 KB | no live update | wasm only |
| (c) Update every row, server-side re-render | **29.5 µs** | 500 µs | 1.18 ms |
| (d) Generate, 1 section | **466 µs** | 612 µs (with gofmt) | no template compiler |
| (d) Generate, 5 sections | **1.69 ms** | 2.57 ms | |
| (d) Generate, 20 sections | **6.25 ms** | 11.7 ms | |

- **Render to HTML is 19 times faster than templ and 39 times faster than go-app**, with no allocation per row.
- **Update:** live updates cost 14 µs for one row and 112 µs for all, 34 and 4.5 times faster than templ's whole-page re-render. oneui's own server-side re-render is also well ahead of templ's.
- **Generate:** oneui is 1.3 to 1.9 times faster than templ's parse, generate and gofmt. templ without its gofmt step (`templ-nofmt`, 2.1 ms at 20 sections) is faster than oneui, but it also checks less (Go expressions are left to the Go compiler); the like-for-like row is the one with gofmt, since oneui's output is formatted and checked.
- **Behind:** one row. Mounting a cold context to a change set takes 736 µs against go-app's element-tree build at 687 µs, 7% slower, with 38% fewer allocations; warm (a long-lived context) it is 575 µs, ahead. templ has no counterpart to the mount, which creates the nodes later updates patch.

## benchstat

```
goos: linux
goarch: amd64
pkg: recursiveai.org/go/oneuibench
cpu: AMD Ryzen 9 7950X3D 16-Core Processor          
                                    │   all.txt    │
                                    │    sec/op    │
Render/oneui-html-24                  28.29µ ±  5%
Render/oneui-changeset-24             735.5µ ± 12%
Render/oneui-dom-24                   2.199m ± 25%
Render/oneui-dom-html-24              2.368m ± 12%
Render/oneui-changeset-warm-24        574.5µ ± 27%
Render/oneui-dom-warm-24              1.315m ±  9%
Render/templ-24                       536.9µ ±  7%
Render/goapp-tree-24                  687.3µ ±  8%
Render/goapp-html-24                  1.114m ±  7%
UpdateOne/oneui-changeset-24          13.94µ ± 10%
UpdateOne/oneui-dom-24                15.56µ ±  8%
UpdateOne/oneui-html-rerender-24      29.05µ ±  3%
UpdateOne/templ-24                    470.8µ ±  3%
UpdateOne/goapp-rerender-24           1.084m ±  4%
UpdateAll/oneui-changeset-24          111.9µ ± 14%
UpdateAll/oneui-dom-24                143.6µ ± 12%
UpdateAll/oneui-html-rerender-24      29.46µ ±  2%
UpdateAll/templ-24                    499.9µ ± 10%
UpdateAll/goapp-rerender-24           1.183m ±  7%
Generate/oneui/sections=1-24          466.0µ ±  6%
Generate/templ/sections=1-24          612.1µ ±  4%
Generate/templ-nofmt/sections=1-24    143.9µ ±  7%
Generate/oneui/sections=5-24          1.685m ±  7%
Generate/templ/sections=5-24          2.565m ±  4%
Generate/templ-nofmt/sections=5-24    543.3µ ±  8%
Generate/oneui/sections=20-24         6.247m ±  8%
Generate/templ/sections=20-24         11.65m ± 12%
Generate/templ-nofmt/sections=20-24   2.121m ±  6%
geomean                               463.7µ

                                 │   all.txt    │
                                 │   out-B/op   │
Render/oneui-html-24               77.51Ki ± 0%
Render/oneui-dom-html-24           77.51Ki ± 0%
Render/templ-24                    77.51Ki ± 0%
Render/goapp-html-24               93.14Ki ± 0%
UpdateOne/oneui-changeset-24         17.00 ± 0%
UpdateOne/oneui-dom-24               17.00 ± 0%
UpdateOne/oneui-html-rerender-24   77.51Ki ± 0%
UpdateOne/templ-24                 77.51Ki ± 0%
UpdateOne/goapp-rerender-24        93.14Ki ± 0%
UpdateAll/oneui-changeset-24       18.74Ki ± 0%
UpdateAll/oneui-dom-24             18.74Ki ± 0%
UpdateAll/oneui-html-rerender-24   78.32Ki ± 3%
UpdateAll/templ-24                 78.32Ki ± 3%
UpdateAll/goapp-rerender-24        93.95Ki ± 3%
geomean                            19.73Ki

                                    │    all.txt    │
                                    │     B/op      │
Render/oneui-html-24                    10.00 ± 50%
Render/oneui-changeset-24             2.496Mi ±  0%
Render/oneui-dom-24                   4.614Mi ±  0%
Render/oneui-dom-html-24              5.035Mi ±  0%
Render/oneui-changeset-warm-24        901.8Ki ±  0%
Render/oneui-dom-warm-24              3.036Mi ±  1%
Render/templ-24                       391.3Ki ±  0%
Render/goapp-tree-24                  1.618Mi ±  0%
Render/goapp-html-24                  2.039Mi ±  0%
UpdateOne/oneui-changeset-24          8.073Ki ±  0%
UpdateOne/oneui-dom-24                8.142Ki ±  0%
UpdateOne/oneui-html-rerender-24        10.50 ± 52%
UpdateOne/templ-24                    391.2Ki ±  0%
UpdateOne/goapp-rerender-24           2.039Mi ±  0%
UpdateAll/oneui-changeset-24          129.7Ki ±  0%
UpdateAll/oneui-dom-24                225.8Ki ±  0%
UpdateAll/oneui-html-rerender-24        8.000 ± 38%
UpdateAll/templ-24                    395.0Ki ±  0%
UpdateAll/goapp-rerender-24           2.049Mi ±  0%
Generate/oneui/sections=1-24          202.1Ki ±  0%
Generate/templ/sections=1-24          201.1Ki ±  0%
Generate/templ-nofmt/sections=1-24    106.7Ki ±  0%
Generate/oneui/sections=5-24          728.8Ki ±  0%
Generate/templ/sections=5-24          819.5Ki ±  0%
Generate/templ-nofmt/sections=5-24    404.3Ki ±  0%
Generate/oneui/sections=20-24         2.873Mi ±  0%
Generate/templ/sections=20-24         4.277Mi ±  0%
Generate/templ-nofmt/sections=20-24   1.500Mi ±  0%
geomean                               188.3Ki

                                    │    all.txt    │
                                    │   allocs/op   │
Render/oneui-html-24                   0.000 ± 0%
Render/oneui-changeset-24             14.77k ± 0%
Render/oneui-dom-24                   22.30k ± 0%
Render/oneui-dom-html-24              24.66k ± 0%
Render/oneui-changeset-warm-24        12.82k ± 0%
Render/oneui-dom-warm-24              20.31k ± 0%
Render/templ-24                       13.13k ± 0%
Render/goapp-tree-24                  23.91k ± 0%
Render/goapp-html-24                  25.63k ± 0%
UpdateOne/oneui-changeset-24           7.000 ± 0%
UpdateOne/oneui-dom-24                 9.000 ± 0%
UpdateOne/oneui-html-rerender-24       0.000 ± 0%
UpdateOne/templ-24                    13.13k ± 0%
UpdateOne/goapp-rerender-24           25.63k ± 0%
UpdateAll/oneui-changeset-24          2.823k ± 0%
UpdateAll/oneui-dom-24                2.825k ± 0%
UpdateAll/oneui-html-rerender-24       0.000 ± 0%
UpdateAll/templ-24                    13.30k ± 0%
UpdateAll/goapp-rerender-24           25.96k ± 0%
Generate/oneui/sections=1-24          4.019k ± 0%
Generate/templ/sections=1-24          3.696k ± 0%
Generate/templ-nofmt/sections=1-24    1.432k ± 0%
Generate/oneui/sections=5-24          14.95k ± 0%
Generate/templ/sections=5-24          14.97k ± 0%
Generate/templ-nofmt/sections=5-24    5.785k ± 0%
Generate/oneui/sections=20-24         56.07k ± 0%
Generate/templ/sections=20-24         57.49k ± 0%
Generate/templ-nofmt/sections=20-24   22.34k ± 0%
geomean                                           ¹
¹ summaries must be >0 to compute geomean
```

## Fuzz

Each target ran 5 minutes with 4 workers (`bench/fuzz.sh 5m`), two targets one after the other per 4-core heavy lease, on commit `54e6eb2`. 0 crashers in any: no new file appeared under a `testdata/fuzz` directory and no log held a failure. The exec count is the last figure the fuzzer printed (it prints it only when it finds something new, so it is a lower bound of the total); new corpus entries are the "new interesting" count of the run. `FuzzRenderHTML` is a differential target: random text, class and style inputs through `RenderHTML` against a mount (after the normalisation in `internal/htmlnorm`). `FuzzGraphemeBreaks` checks structural properties of the cluster breaker.

| Target | Job | Duration | Workers | Execs (last line) | New corpus entries | Crashers |
|---|---|---:|---:|---:|---:|---:|
| FuzzParse | `j_646v0ata98` | 5 m | 4 | 36,679,666 | 357 | 0 |
| FuzzParseCSS | `j_646v0ata98` | 5 m | 4 | 20,101,996 | 400 | 0 |
| FuzzDecodeBinary | `j_6rhbasw5p3` | 5 m | 4 | 57,203,809 | 84 | 0 |
| FuzzDecodeJSON | `j_6rhbasw5p3` | 5 m | 4 | 44,127,154 | 371 | 0 |
| FuzzDecodeEvent | `j_n1257768td` | 5 m | 4 | 37,627,327 | 392 | 0 |
| FuzzCompile | `j_n1257768td` | 5 m | 4 | 37,178,009 | 609 | 0 |
| FuzzApply | `j_tpj2493dct` | 5 m | 4 | 39,012,222 | 380 | 0 |
| FuzzRenderHTML | `j_tpj2493dct` | 5 m | 4 | 2,522,071 | 180 | 0 |
| FuzzStyleSheetRule | `j_m3mvcm9kdy` | 5 m | 4 | 19,394,273 | 425 | 0 |
| FuzzParseLength | `j_m3mvcm9kdy` | 5 m | 4 | 37,385,526 | 43 | 0 |
| FuzzParseEasing | `j_c14cqrrj25` | 5 m | 4 | 35,301,793 | 324 | 0 |
| FuzzHex | `j_c14cqrrj25` | 5 m | 4 | 36,043,119 | 176 | 0 |
| FuzzGraphemeBreaks | `j_k16a0hsec7` | 5 m | 4 | 229,054 | 202 | 0 |

Earlier short runs (90 s and 48 s per target, jobs `j_94m8jfg2ng` and `j_k1b86kb7qf`) also found nothing.

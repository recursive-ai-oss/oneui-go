# Benchmark method

The same small application, a list of 1,000 rows, written idiomatically three ways and measured on the rows below. Everything here runs natively (`CGO_ENABLED=0`) with `testing.B`, `-benchmem` and `b.Loop`.

| | Library | Version | How it is used |
|---|---|---|---|
| oneui | `recursiveai.org/go/oneui` | this checkout | `oneui generate` compiles `oneuiapp/List.html` and the `List` struct; the component is mounted in a `oneui.Context` whose sink is either a discarding sink or the reference document (`oneui/dom`) |
| templ | `github.com/a-h/templ` | v0.3.1118 | `templapp/list.templ` compiled by `templ generate` (same version); `List(rows).Render(ctx, w)` |
| go-app | `github.com/maxence-charriere/go-app/v10` | v10.1.11 | `goapp.List` is an `app.Compo` whose `Render` builds the element tree; `app.HTMLString` serialises it |

The competitors are used only through their published modules and the API pages on pkg.go.dev, and their output is judged as a black box.

## The application

A `<ul class="list">` of rows. Row *i* is `<li class="row [done]"><span class="id">i</span><a href="#/i">Row i vN</a></li>`: a static class, a conditional class, an interpolated number, an interpolated attribute and an interpolated text. The oneui version is a keyed `each` block. The templ version is a `for` loop with `templ.KV`. The go-app version is `app.Range(...).Slice`.

`oneuiapp.Row` is declared beside the component because `oneui generate` reads the types a template uses from the component's own package.

## Correctness first

`TestOutputsAgree` runs before any timing (`run.sh` stops if it fails). It renders the list with all three (oneui through `RenderHTML` as well as through a mount), and compares the normalised markup of the `<ul>`: parsed with `golang.org/x/net/html`, attributes and class tokens sorted, indentation whitespace dropped. It checks three states: the initial 1,000 rows, after one row's text changed, and after every row's text and done flag changed. For oneui the markup is the reference document after the change sets were applied, so the check also proves that the incremental updates leave the same document a fresh render gives.

## Rows

**(a) Render: `BenchmarkRender`.** Produce the list of 1,000 rows from nothing. Two jobs are measured, and reported as two rows.

*Render to HTML* is the like-for-like row against templ and go-app: markup out, nothing retained.

| Sub-benchmark | What is timed |
|---|---|
| `oneui-html` | the generated `RenderHTML(w)`: markup written to a reused `bytes.Buffer`, no nodes and no change set |
| `templ` | `List(rows).Render` into a reused `bytes.Buffer` |
| `goapp-html` | `(*List).Render()` and `app.HTMLString`: the element tree built, then serialised |

*Mount to change set* is the work templ does not do: create the retained nodes that later updates patch, in a form any backend can apply.

| Sub-benchmark | What is timed |
|---|---|
| `oneui-changeset` | New context, mount, commit: the component creates its nodes and the change set is encoded as a change list and handed to a sink that drops it. Includes growing the context's buffers from empty |
| `oneui-dom` | The same, applied to a new reference document (`dom.New`) |
| `oneui-dom-html` | The same, then the document serialised to HTML (`Document.HTML`): the closest to the other libraries' output |
| `oneui-changeset-warm`, `oneui-dom-warm` | A long-lived context: the list is emptied (untimed) and refilled with the 1,000 rows. Buffers the context keeps are already grown, as in a running app |
| `goapp-tree` | `(*List).Render()`: building the element tree only, go-app's counterpart of the mount |

Mounting is a different job from templ's string render, so it is compared with go-app's tree build and not claimed against templ. The `oneui-dom-html` row (mount, then serialise the reference document) is kept to show what a mount costs when the markup is wanted from it.

**(b) Update one row: `BenchmarkUpdateOne`.** Change the text of row 500 of 1,000, alternating between two labels so each iteration is a real change.

| Sub-benchmark | What is timed |
|---|---|
| `oneui-changeset`, `oneui-dom` | `NotifyRowsChanged` and `Commit`: the component recomputes its bindings, produces a change set holding only what changed and a sink (dropping or the reference document) applies it |
| `oneui-html-rerender` | the whole list rendered again with `RenderHTML`: oneui's server-side re-render, the like-for-like row against templ's |
| `templ` | the whole list re-rendered to a buffer: templ has no live update, so the honest comparison is a server-side re-render, whose output replaces the page or a fragment |
| `goapp-rerender` | `Render()` and `app.HTMLString` of the whole list. **This is not go-app's update.** In a browser go-app diffs the new tree against the mounted one and patches the real DOM through `syscall/js`; that needs a wasm runtime and a browser and is out of reach for a native benchmark. The row shows what its render function costs |

`out-B/op` is the size of what a client has to receive: for oneui the binary change set, for the others the markup.

**(c) Update every row: `BenchmarkUpdateAll`.** Same, changing the text and the done flag of all 1,000 rows. The same sub-benchmarks.

**(d) Generate: `BenchmarkGenerate`.** One template compiled from source text to checked Go, at 1, 5 and 20 sections. A section is a heading, a conditional note and a keyed list with a class toggle, an interpolated attribute and an event handler, written once as a oneui template and once as a templ template. Twenty is the largest size oneui's limit of 63 state fields allows (three fields per section).

| Sub-benchmark | What is timed |
|---|---|
| `oneui` | `gen.Generate`: parse the template and the component's Go source, check every binding and expression, emit and gofmt the Go |
| `templ` | `parser.ParseString`, `generator.Generate`, then `go/format.Source`: the steps `templ generate` runs per file |
| `templ-nofmt` | the same without the gofmt step |

templ's compiler checks less at generate time (Go expressions are left to the Go compiler), so the like-for-like row is `templ` (with the gofmt step), and `templ-nofmt` shows how much of its time that is. go-app has no template compiler: its components are Go code, so it has no row.

## Out of reach

- go-app's real update path (tree diff and DOM patch) and its mount run only in a browser (`GOOS=js`). No native number exists for them; `goapp-*` rows are render-function costs.
- The browser backend of oneui is not measured here; its cost is dominated by the DOM.

## Running

```
cd bench
./run.sh             # three counts of every benchmark, machine record in .cache/results
./fuzz.sh 3m         # the library's fuzz targets, 3 minutes each, one at a time (ONLY=regexp picks some)
```

The module needs the workspace in `go.work` (it names the checkout one level up), so it runs from a plain checkout without publishing oneui. Compare two runs with `benchstat`. `RESULTS.md` holds the published numbers.

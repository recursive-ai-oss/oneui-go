package bench_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/maxence-charriere/go-app/v10/pkg/app"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneuibench"
	"recursiveai.org/go/oneuibench/goapp"
	"recursiveai.org/go/oneuibench/oneuiapp"
	"recursiveai.org/go/oneuibench/templapp"
)

const listSize = 1000

// discard is a sink that drops every change set: it measures the component
// side alone, without a document applying what it produced.
type discard struct{}

func (discard) Apply(changeset.ChangeSet) error { return nil }

// labels[g][i] is the text of row i+1 in generation g, built once so label
// construction is outside every timed loop.
var labels = func() (l [2][]string) {
	for g := range l {
		l[g] = make([]string, listSize)
		for i := range l[g] {
			l[g][i] = bench.Label(i+1, g)
		}
	}
	return
}()

func mountOneUI(tb testing.TB, sink changeset.Sink) (*oneui.Context, *oneuiapp.List) {
	tb.Helper()
	ctx := oneui.New(sink, oneui.WithScheduler(&oneui.ManualScheduler{}))
	l := &oneuiapp.List{Rows: oneuiapp.FromBench(bench.Rows(listSize))}
	if err := ctx.Mount(l); err != nil {
		tb.Fatal(err)
	}
	if err := ctx.Commit(); err != nil {
		tb.Fatal(err)
	}
	return ctx, l
}

func templHTML(rows []bench.Row, buf *bytes.Buffer) error {
	buf.Reset()
	return templapp.List(rows).Render(context.Background(), buf)
}

func goappHTML(l *goapp.List) string { return app.HTMLString(l.Render()) }

// TestOutputsAgree is the correctness check that runs before any timing: the
// three implementations render the same document for the initial rows, after
// one row changed and after every row changed.
func TestOutputsAgree(t *testing.T) {
	norm := func(who, markup string) string {
		n, err := bench.Normalize(markup)
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		return n
	}
	rows := bench.Rows(listSize)
	doc := dom.New()
	ctx := oneui.New(doc, oneui.WithScheduler(&oneui.ManualScheduler{}))
	ol := &oneuiapp.List{Rows: oneuiapp.FromBench(rows)}
	if err := ctx.Mount(ol); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	gl := &goapp.List{Rows: rows}
	var buf bytes.Buffer

	check := func(step string) {
		t.Helper()
		var fast bytes.Buffer
		if err := ol.RenderHTML(&fast); err != nil {
			t.Fatal(err)
		}
		if fast.String() != doc.HTML() {
			t.Fatalf("%s: oneui RenderHTML differs from the mounted document", step)
		}
		if err := templHTML(rows, &buf); err != nil {
			t.Fatal(err)
		}
		want := norm("templ", buf.String())
		if len(want) < 60*len(rows) {
			t.Fatalf("%s: templ output is suspiciously short (%d bytes)", step, len(want))
		}
		if got := norm("oneui", doc.HTML()); got != want {
			t.Fatalf("%s: oneui differs from templ\noneui: %.300s\ntempl: %.300s", step, got, want)
		}
		if got := norm("go-app", goappHTML(gl)); got != want {
			t.Fatalf("%s: go-app differs from templ\ngo-app: %.300s\ntempl:  %.300s", step, got, want)
		}
	}
	check("initial")

	rows[500].Label = labels[1][500]
	gl.Rows = rows
	ol.SetLabel(500, labels[1][500])
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	check("one row")

	for i := range rows {
		rows[i].Label, rows[i].Done = labels[0][i], true
	}
	ol.SetAll(func(id int) string { return labels[0][id-1] }, true)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	check("every row")
}

// BenchmarkRender builds a list of 1,000 rows from nothing and serialises or
// hands it to a document.
func BenchmarkRender(b *testing.B) {
	rows := bench.Rows(listSize)
	// render to HTML: the generated string renderer against templ and go-app's HTMLString.
	b.Run("oneui-html", func(b *testing.B) {
		var buf bytes.Buffer
		l := &oneuiapp.List{Rows: oneuiapp.FromBench(rows)}
		b.ReportAllocs()
		for b.Loop() {
			buf.Reset()
			if err := l.RenderHTML(&buf); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(buf.Len()), "out-B/op")
	})
	b.Run("oneui-changeset", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			mountOneUI(b, discard{})
		}
	})
	b.Run("oneui-dom", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			mountOneUI(b, dom.New())
		}
	})
	b.Run("oneui-dom-html", func(b *testing.B) {
		b.ReportAllocs()
		var n int
		for b.Loop() {
			d := dom.New()
			mountOneUI(b, d)
			n = len(d.HTML())
		}
		b.ReportMetric(float64(n), "out-B/op")
	})
	// warm: a long-lived context whose list is emptied (untimed) and filled
	// with the 1,000 rows again, so buffers the context keeps are already
	// grown, as in a running app.
	warm := func(b *testing.B, sink changeset.Sink) {
		ctx, l := mountOneUI(b, sink)
		oneRows := oneuiapp.FromBench(rows)
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			l.SetRows(nil)
			if err := ctx.Commit(); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
			l.SetRows(oneRows)
			if err := ctx.Commit(); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("oneui-changeset-warm", func(b *testing.B) { warm(b, discard{}) })
	b.Run("oneui-dom-warm", func(b *testing.B) { warm(b, dom.New()) })
	b.Run("templ", func(b *testing.B) {
		var buf bytes.Buffer
		b.ReportAllocs()
		for b.Loop() {
			if err := templHTML(rows, &buf); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(buf.Len()), "out-B/op")
	})
	b.Run("goapp-tree", func(b *testing.B) {
		l := &goapp.List{Rows: rows}
		b.ReportAllocs()
		for b.Loop() {
			_ = l.Render()
		}
	})
	b.Run("goapp-html", func(b *testing.B) {
		l := &goapp.List{Rows: rows}
		var n int
		b.ReportAllocs()
		for b.Loop() {
			n = len(goappHTML(l))
		}
		b.ReportMetric(float64(n), "out-B/op")
	})
}

// changeBytes is the encoded size of the change set a mutation produces.
func changeBytes(tb testing.TB, mutate func(g int), ctx *oneui.Context, rec *recorder) int {
	tb.Helper()
	rec.last = 0
	mutate(1)
	if err := ctx.Commit(); err != nil {
		tb.Fatal(err)
	}
	return rec.last
}

// recorder wraps a sink and remembers the binary size of the last change set.
type recorder struct {
	inner changeset.Sink
	last  int
}

func (r *recorder) Apply(cs changeset.ChangeSet) error {
	r.last = len(cs.AppendBinary(nil))
	return r.inner.Apply(cs)
}

// update runs one update row: what is changed per iteration is a single row
// ("one") or every row ("all").
func update(b *testing.B, all bool) {
	rows := bench.Rows(listSize)
	mid := listSize / 2
	touch := func(rows []bench.Row, g int) {
		if all {
			for i := range rows {
				rows[i].Label, rows[i].Done = labels[g&1][i], g&1 == 1
			}
		} else {
			rows[mid].Label = labels[g&1][mid]
		}
	}
	oneuiRun := func(b *testing.B, mk func() changeset.Sink) {
		sink := mk()
		rec := &recorder{inner: sink}
		ctx, l := mountOneUI(b, rec)
		step := func(g int) {
			if all {
				l.SetAll(func(id int) string { return labels[g&1][id-1] }, g&1 == 1)
			} else {
				l.SetLabel(mid, labels[g&1][mid])
			}
		}
		size := changeBytes(b, step, ctx, rec)
		b.ReportAllocs()
		g := 1
		for b.Loop() {
			g++
			step(g)
			if err := ctx.Commit(); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(size), "out-B/op")
	}
	b.Run("oneui-changeset", func(b *testing.B) { oneuiRun(b, func() changeset.Sink { return discard{} }) })
	b.Run("oneui-dom", func(b *testing.B) { oneuiRun(b, func() changeset.Sink { return dom.New() }) })
	b.Run("oneui-html-rerender", func(b *testing.B) {
		l := &oneuiapp.List{Rows: oneuiapp.FromBench(bench.Rows(listSize))}
		var buf bytes.Buffer
		b.ReportAllocs()
		g := 1
		for b.Loop() {
			g++
			buf.Reset()
			if all {
				for i := range l.Rows {
					l.Rows[i].Label, l.Rows[i].Done = labels[g&1][i], g&1 == 1
				}
			} else {
				l.Rows[mid].Label = labels[g&1][mid]
			}
			if err := l.RenderHTML(&buf); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(buf.Len()), "out-B/op")
	})
	b.Run("templ", func(b *testing.B) {
		var buf bytes.Buffer
		b.ReportAllocs()
		g := 1
		for b.Loop() {
			g++
			touch(rows, g)
			if err := templHTML(rows, &buf); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(buf.Len()), "out-B/op")
	})
	b.Run("goapp-rerender", func(b *testing.B) {
		l := &goapp.List{Rows: rows}
		var n int
		b.ReportAllocs()
		g := 1
		for b.Loop() {
			g++
			touch(rows, g)
			n = len(goappHTML(l))
		}
		b.ReportMetric(float64(n), "out-B/op")
	})
}

// BenchmarkUpdateOne changes the text of one row in 1,000.
func BenchmarkUpdateOne(b *testing.B) { update(b, false) }

// BenchmarkUpdateAll changes the text and the done flag of every row.
func BenchmarkUpdateAll(b *testing.B) { update(b, true) }

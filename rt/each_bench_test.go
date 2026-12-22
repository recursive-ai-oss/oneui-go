package rt_test

import (
	"fmt"
	"slices"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

// line is a value item that holds a slice, so it is not a plain value type.
type line struct {
	ID   int
	Text string
	Tags []string
}

// sameLine is line with a Same method, so unchanged rows are skipped.
type sameLine line

func (l sameLine) Same(p sameLine) bool {
	return l.ID == p.ID && l.Text == p.Text && slices.Equal(l.Tags, p.Tags)
}

var _ oneui.RowItem[sameLine] = sameLine{}

func mountLines[T any](tb testing.TB, n int, mk func(i int) T, id func(T) int, name func(T) string) (*listOf[T], *oneui.Context, *dom.Document) {
	d := dom.New()
	items := make([]T, n)
	for i := range items {
		items[i] = mk(i)
	}
	c := &listOf[T]{Items: items, Suffix: "x", id: id, name: name}
	ctx := oneui.New(d, oneui.WithScheduler(&oneui.ManualScheduler{}))
	if err := ctx.Mount(c); err != nil {
		tb.Fatal(err)
	}
	return c, ctx, d
}

// A list of rows that change one at a time: only the changed row writes.
func BenchmarkEachUpdateOneRow(b *testing.B) {
	const n = 2000
	b.Run("plain", func(b *testing.B) {
		c, ctx, d := mountLines(b, n, func(i int) item { return item{i, fmt.Sprint("t", i)} },
			func(i item) int { return i.ID }, func(i item) string { return i.Name })
		benchEdit(b, c, ctx, d, func(items []item, k int) { items[7].Name = fmt.Sprint("e", k) })
	})
	b.Run("holds-slice", func(b *testing.B) {
		c, ctx, d := mountLines(b, n, func(i int) line { return line{i, fmt.Sprint("t", i), nil} },
			func(i line) int { return i.ID }, func(i line) string { return i.Text })
		benchEdit(b, c, ctx, d, func(items []line, k int) { items[7].Text = fmt.Sprint("e", k) })
	})
	b.Run("holds-slice-with-Same", func(b *testing.B) {
		c, ctx, d := mountLines(b, n, func(i int) sameLine { return sameLine{i, fmt.Sprint("t", i), nil} },
			func(i sameLine) int { return i.ID }, func(i sameLine) string { return i.Text })
		benchEdit(b, c, ctx, d, func(items []sameLine, k int) { items[7].Text = fmt.Sprint("e", k) })
	})
}

func benchEdit[T any](b *testing.B, c *listOf[T], ctx *oneui.Context, d *dom.Document, edit func([]T, int)) {
	b.ReportAllocs()
	k := 0
	for b.Loop() {
		k++
		edit(c.Items, k)
		c.Invalidate(0)
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if got := texts(d); len(got) == 0 {
		b.Fatal("no rows")
	}
}

// A Same method lets a list of non-plain items skip unchanged rows, and the
// changed row and the component state still reach their bindings.
func TestEachSkipsRowsOfItemsThatSayTheyAreSame(t *testing.T) {
	reads := 0
	c, ctx, d := mountLines(t, 3, func(i int) sameLine { return sameLine{i, fmt.Sprint("t", i), []string{"a"}} },
		func(i sameLine) int { return i.ID }, func(i sameLine) string { reads++; return i.Text })
	if got := texts(d); got != "t0/x,t1/x,t2/x" || reads != 3 {
		t.Fatalf("mounted %q after %d reads", got, reads)
	}
	reads = 0
	c.Items[1].Text = "T1"
	c.Invalidate(0)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "t0/x,T1/x,t2/x" || reads != 1 {
		t.Fatalf("after an edit %q, %d reads, want 1", got, reads)
	}
	// A change Same does not report is not seen: the contract is Same's.
	reads = 0
	c.Items = []sameLine{{0, "t0", []string{"a"}}, {1, "T1", []string{"a"}}, {2, "t2", []string{"a"}}}
	c.Invalidate(0)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if reads != 0 {
		t.Fatalf("unchanged rows were read %d times", reads)
	}
	c.Suffix = "y"
	c.Invalidate(1)
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := texts(d); got != "t0/y,T1/y,t2/y" || reads != 3 {
		t.Fatalf("after a state change %q, %d reads", got, reads)
	}
}

// The cost of a change to a long list should follow the change, not the list.
func BenchmarkEachLongList(b *testing.B) {
	const n = 100_000
	mount := func(b *testing.B) (*listOf[item], *oneui.Context) {
		c, ctx, _ := mountLines(b, n, func(i int) item { return item{i, "t"} },
			func(i item) int { return i.ID }, func(i item) string { return i.Name })
		return c, ctx
	}
	commit := func(b *testing.B, ctx *oneui.Context) {
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("append", func(b *testing.B) {
		c, ctx := mount(b)
		next := n
		b.ReportAllocs()
		for b.Loop() {
			// The last row is replaced, so the list keeps its length and no
			// other row moves.
			c.Items = append(c.Items[:n-1], item{next, "new"})
			next++
			c.Invalidate(0)
			commit(b, ctx)
		}
	})
	b.Run("unrelated-state", func(b *testing.B) {
		c, ctx := mount(b)
		b.ReportAllocs()
		for b.Loop() {
			c.Invalidate(5)
			commit(b, ctx)
		}
	})
}

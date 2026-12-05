package ui

import (
	"fmt"
	"testing"
)

// benchTree builds a list of n rows, each a row of three cells, styled by a sheet.
func benchTree(tb testing.TB, n int) *Tree {
	tb.Helper()
	tr := NewTree(MonospaceMeasurer{})
	if err := tr.SetViewport(800, 600, 1); err != nil {
		tb.Fatal(err)
	}
	sh := NewStyleSheet()
	for _, r := range []struct {
		sel string
		f   func(*Style)
	}{
		{".row", func(s *Style) { s.Gap(Px(4)).Padding(Px(2)) }},
		{".cell", func(s *Style) { s.Grow(1).Background(RGB(0xeeeeee)) }},
		{".row > .cell:first-child", func(s *Style) { s.Background(RGB(0xdddddd)) }},
	} {
		if err := sh.Rule(r.sel, r.f); err != nil {
			tb.Fatal(err)
		}
	}
	tr.AddStyleSheet(sh)
	col := Column().Width(Percent(100))
	for i := 0; i < n; i++ {
		row := Row().Class("row").Height(Px(20))
		for j := 0; j < 3; j++ {
			_ = row.Add(Label(fmt.Sprintf("cell %d.%d", i, j)).Class("cell"))
		}
		_ = col.Add(row)
	}
	_ = tr.Root().Add(col)
	return tr
}

func BenchmarkLayout(b *testing.B) {
	tr := benchTree(b, 200)
	tr.Update()
	b.ReportAllocs()
	for b.Loop() {
		tr.Root().Style(func(s *Style) {}) // marks the tree dirty
		tr.Update()
	}
}

func BenchmarkStyleResolve(b *testing.B) {
	tr := benchTree(b, 200)
	tr.Update()
	b.ReportAllocs()
	for b.Loop() {
		tr.cascadeAll()
	}
}

func BenchmarkDisplayList(b *testing.B) {
	tr := benchTree(b, 200)
	tr.Update()
	if len(tr.Frame().Commands) == 0 {
		b.Fatal("empty display list")
	}
	b.ReportAllocs()
	for b.Loop() {
		tr.Frame()
	}
}

func BenchmarkHitTest(b *testing.B) {
	tr := benchTree(b, 200)
	tr.Update()
	if tr.HitTest(10, 10) == nil {
		b.Fatal("no hit")
	}
	b.ReportAllocs()
	for b.Loop() {
		tr.HitTest(300, 300)
	}
}

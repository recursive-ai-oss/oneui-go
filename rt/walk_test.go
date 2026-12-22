package rt_test

import (
	"slices"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/rt"
)

// A binding may dispose or add sibling scopes while the parent scope is walking
// them: the others still run exactly once, and no disposed one runs.
func TestRunWithScopesDisposedAndAddedDuringTheWalk(t *testing.T) {
	ctx := oneui.New(dom.New())
	c := &bare{}
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	root := rt.NewScope(ctx, &c.Base)
	subs := make([]*rt.Scope, 5)
	var ran []int
	act := func() {}
	for i := range subs {
		subs[i] = root.Sub()
		subs[i].Watch(1, false, func() {
			ran = append(ran, i)
			if i == 1 {
				act()
			}
		})
	}
	act = func() {
		subs[0].Dispose() // already run
		subs[1].Dispose() // running
		subs[3].Dispose() // not reached yet
		root.Sub().Watch(1, false, func() { ran = append(ran, 9) })
	}
	root.Run(1)
	if want := []int{0, 1, 2, 4}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	ran, act = nil, func() {}
	root.Run(1)
	if want := []int{2, 4, 9}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	// Disposing the parent from inside its own walk ends the walk.
	ran = nil
	subs[2].Watch(1, false, root.Dispose)
	root.Run(1)
	if want := []int{2}; !slices.Equal(ran, want) || !root.Disposed() || !subs[4].Disposed() {
		t.Fatalf("ran %v, want %v; disposed %v %v", ran, want, root.Disposed(), subs[4].Disposed())
	}
}

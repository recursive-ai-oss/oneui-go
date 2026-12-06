package oneui_test

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

// Define keeps a factory for a tag; Create calls it for every new component,
// and Tags lists the tags in byte order.
func ExampleRegistry() {
	reg := oneui.NewRegistry()
	for _, tag := range []string{"x-clock", "a-card", "x-chart"} {
		if err := reg.Define(tag, func() oneui.Component { return &Clock{Time: tag} }); err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(reg.Tags())
	fmt.Println(reg.IsDefined("x-clock"), reg.IsDefined("x-other"))

	c, _ := reg.Create("x-clock")
	ctx := oneui.New(dom.New())
	fmt.Println(ctx.Mount(c), c.(*Clock).Time)

	// Errors are values.
	err := reg.Define("x-clock", func() oneui.Component { return &Clock{} })
	fmt.Println(errors.Is(err, oneui.ErrTagDefined))
	err = reg.Define("Clock", func() oneui.Component { return &Clock{} })
	fmt.Println(errors.Is(err, oneui.ErrInvalidTag))
	_, err = reg.Create("x-missing")
	fmt.Println(errors.Is(err, oneui.ErrNotDefined))
	// Output:
	// [a-card x-chart x-clock]
	// true false
	// <nil> x-clock
	// true
	// true
	// true
}

func TestRegistryTagRules(t *testing.T) {
	f := func() oneui.Component { return &Clock{} }
	good := []string{"x-a", "my-element-2", "x-", "a-z", "x-a.b_c", "x-é"}
	bad := []string{"", "card", "X-card", "x-Card", "1-card", "-card", "x-ca rd", "font-face", "annotation-xml", "color-profile", "missing-glyph", "font-face-uri", "font-face-format", "font-face-name", "font-face-src"}
	for _, tag := range good {
		if err := oneui.NewRegistry().Define(tag, f); err != nil {
			t.Errorf("Define(%q) = %v", tag, err)
		}
	}
	for _, tag := range bad {
		r := oneui.NewRegistry()
		if err := r.Define(tag, f); !errors.Is(err, oneui.ErrInvalidTag) {
			t.Errorf("Define(%q) = %v, want ErrInvalidTag", tag, err)
		}
		if r.IsDefined(tag) || len(r.Tags()) != 0 {
			t.Errorf("%q left a definition", tag)
		}
	}
	var zero oneui.Registry
	if err := zero.Define("x-a", nil); !errors.Is(err, oneui.ErrNilFactory) {
		t.Errorf("nil factory: %v", err)
	}
	if err := zero.Define("x-a", func() oneui.Component { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := zero.Create("x-a"); !errors.Is(err, oneui.ErrFactoryResult) || !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Errorf("nil result: %v", err)
	}
}

func TestRegistryRace(t *testing.T) {
	r := oneui.NewRegistry()
	var wins atomic.Int64
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r.Define("x-card", func() oneui.Component { return &Clock{} }) == nil {
				wins.Add(1)
			}
			r.Tags()
			r.IsDefined("x-card")
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d winners, want 1", wins.Load())
	}
	d1, d2 := oneui.DefaultRegistry(), oneui.DefaultRegistry()
	if d1 != d2 {
		t.Fatal("default registry differs between calls")
	}
}

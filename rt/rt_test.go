package rt_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/rt"
)

func expectPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		msg, _ := r.(string)
		if !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want a message containing %q", r, want)
		}
	}()
	f()
}

// A generated file written for another runtime version stops the program at
// start-up with a message that says what to do.
func TestRequireRefusesAnotherVersion(t *testing.T) {
	rt.Require(rt.RuntimeVersion, "ok_oneui.go")
	expectPanic(t, "run go generate again", func() { rt.Require(rt.RuntimeVersion+1, "old_oneui.go") })
}

type bare struct{ oneui.Base }

func (*bare) Build(parent, before oneui.NodeID) {}
func (*bare) Update(uint64)                      {}

// Overwriting the runtime slot breaks Update; the panic names the component.
func TestUpdateWithoutScopeNamesTheComponent(t *testing.T) {
	c := &bare{}
	ctx := oneui.New(dom.New())
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	c.SetRuntime("something else")
	expectPanic(t, "*rt_test.bare has no update scope", func() { rt.Update(c, 1) })
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{{nil, ""}, {true, "true"}, {int8(-3), "-3"}, {uint16(7), "7"}, {1.5, "1.5"}, {float32(0.1), "0.1"}, {"s", "s"}} {
		if got := rt.Format(tc.in); got != tc.want {
			t.Errorf("Format(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

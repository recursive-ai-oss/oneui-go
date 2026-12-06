package reloadimpl

import (
	"reflect"
	"testing"

	"recursiveai.org/go/oneui"
)

type aliasComp struct{ oneui.Base }

func (*aliasComp) Build(parent, before oneui.NodeID) {}
func (*aliasComp) Update(dirty uint64)               {}

// A main package's types report the path "main", not the import path the generated code registers
// under, so Register also files the package under the path its components report.
func TestRegisterUnderRuntimePath(t *testing.T) {
	Register(Package{
		ImportPath: "example.test/not-the-runtime-path",
		Components: map[string]func() oneui.Component{"aliasComp": func() oneui.Component { return &aliasComp{} }},
	})
	rp := reflect.TypeOf(aliasComp{}).PkgPath()
	mu.Lock()
	a, b := packages["example.test/not-the-runtime-path"], packages[rp]
	mu.Unlock()
	if a == nil || a != b {
		t.Fatalf("package under its import path %p and under %q: %p", a, rp, b)
	}
}

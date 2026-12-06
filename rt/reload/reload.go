// Package reload is the part of template reload that generated code calls in
// programs built with the oneui_reload tag. It is for generated code only and
// outside the compatibility promise, like its parent package rt. The public
// side of template reload is package recursiveai.org/go/oneui/reload.
package reload

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/reloadimpl"
)

// Package describes one Go package of components for template reload.
// Generated code registers it from an init function; it is not written by hand.
type Package = reloadimpl.Package

// TypeSource is the Go source of a package that only supplies types to the
// templates of a registered package.
type TypeSource = reloadimpl.TypeSource

// Register makes a package of components known to template reload.
func Register(p Package) { reloadimpl.Register(p) }

// Build creates the nodes of component c from the template of the component
// called name. Generated code calls it from Build.
func Build(c oneui.Component, name string, parent, before oneui.NodeID) {
	reloadimpl.Build(c, name, parent, before)
}

// Update brings the nodes of c bound to the state in dirty up to date.
func Update(c oneui.Component, dirty uint64) { reloadimpl.Update(c, dirty) }

// State reads the state or parameter called name of component c. It reports
// false when c has no such member.
func State(c oneui.Component, name string) (any, bool) { return reloadimpl.State(c, name) }

// SetState sets the state or parameter called name of component c through its
// generated setter, so the nodes bound to it update. value is converted to the
// field's type when Go allows it. It reports false when c has no such member
// or the value does not fit.
func SetState(c oneui.Component, name string, value any) (ok bool) {
	return reloadimpl.SetState(c, name, value)
}

// ContextState reads a state value by a path from a root component: the
// root's type name, then the type names of children (Child or Child[0] for the
// first, Child[1] for the second), and last the state name, for example
// "App/Child[2]/Title". It reports false when nothing is there.
func ContextState(root oneui.Component, path string) (any, bool) {
	return reloadimpl.ContextState(root, path)
}

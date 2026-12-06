// Package reload swaps the template of a running component without restarting
// the program, for debug builds.
//
// A program built with the oneui_reload tag does not run the compiled builders
// that `oneui generate` writes. The generated code hands each component's Build
// and Update to the runtime (package rt/reload), which keeps the package's
// sources, checks a reloaded template against them with the generator's own
// checker, and builds the checked template by interpreting it. The result is
// the same document the compiled builder makes.
//
// Reload follows what the templates can express. A template that compiles and
// uses only expressions, handlers and components the build already has is
// [Applied] in place: the component keeps its state, and elements that are
// still there keep their nodes, so typed text, focus and scroll position stay.
// A template that uses a new expression, handler or component
// [NeedsRebuild] of the program, and a template that does not compile is
// [Rejected]; in both cases the running component is left as it was.
//
// The tool that watches template files calls [Template] with the new text of
// a file. The template is found from the component's type: Counter.html for a
// *Counter.
//
// Everything here runs on the goroutine that owns the component's
// [oneui.Context].
package reload

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/gen"
	"recursiveai.org/go/oneui/internal/reloadimpl"
)

// Status is the outcome of a reload.
type Status int

// The outcomes of [Template].
const (
	// Applied: the running components show the new template and keep their state.
	Applied Status = iota
	// NeedsRebuild: the template uses an expression, handler or component the build does not
	// have, or a name it does not know. The running components are as they were.
	NeedsRebuild
	// Rejected: the template does not compile. The running components are as they were.
	Rejected
)

// String returns the status name.
func (s Status) String() string { return reloadimpl.Status(s).String() }

// Cause is a place in a template that needs a rebuild of the program.
type Cause struct {
	File string
	Line int
	Col  int
}

// Result is what [Template] reports.
type Result struct {
	Status Status
	// Diagnostics are the OUI diagnostics of a rejected template, sorted by line, column and ID.
	Diagnostics []gen.Diagnostic
	// Causes are the places that need a rebuild, in source order, with NeedsRebuild.
	Causes []Cause
}

// Available reports whether template reload is present in this program. It is
// true for every program built with the oneui_reload tag, which is what makes
// the generated code register its components.
func Available() bool { return reloadimpl.Available() }

// Template replaces the template of c's component with text and updates every
// live instance of it. The component is found from c's type, and the template
// is the one named like the type (Counter.html for a Counter). Errors in text
// are results, not errors; the error is for a program without registered
// components or an instance that is not mounted.
func Template(c oneui.Component, text string) (Result, error) {
	r, err := reloadimpl.Template(c, text)
	if err != nil {
		return Result{}, err
	}
	out := Result{Status: Status(r.Status)}
	for _, d := range r.Diagnostics {
		out.Diagnostics = append(out.Diagnostics, gen.Diagnostic{ID: d.ID, File: d.File, Line: d.Line, Col: d.Col, Msg: d.Msg})
	}
	for _, c := range r.Causes {
		out.Causes = append(out.Causes, Cause(c))
	}
	return out, nil
}

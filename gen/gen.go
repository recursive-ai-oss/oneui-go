// Package gen compiles component templates and scoped stylesheets into Go.
//
// A component is a Go struct that embeds oneui.Base, an HTML template
// with the same name (Counter.html) and an optional stylesheet (Counter.css).
// [Generate] checks every name in the template against the struct and writes
// plain Go that creates the nodes and updates only the nodes bound to state
// that changed. Problems are reported as [Diagnostic] values with a stable OUI
// identifier and a file:line:col position. Most users never call this package:
// the oneui command ("oneui generate", see its documentation) reads a
// directory and calls it.
//
// # The struct
//
//	type Counter struct {
//		oneui.Base
//		Count int    `oneui:"state"`
//		Title string `oneui:"param,required"`
//		Input oneui.ElementRef
//	}
//
// A field tagged state is changed through a generated SetCount method, or by
// assigning it in an inline handler (`on:click="{Count++}"`), which the
// generator rewrites to the setter. A field tagged param is state a parent
// sets. A field with no tag is a read-only member: bindings that read it are
// re-checked after every change. At most 63 fields are state or param.
//
// # Output
//
// Output is deterministic: files are gofmt'd, and the same inputs give the
// same bytes. Nothing in it depends on map order or the time.
//
// # Concurrency
//
// Generate keeps no state between calls and may be called from several
// goroutines at once; an [Input] is not modified.
package gen

import (
	"errors"

	"recursiveai.org/go/oneui/internal/compiler"
)

// GeneratedMark is the first line of every generated file. Tools use it to
// tell generated files from hand-written ones.
const GeneratedMark = compiler.GeneratedMark

// ErrDiagnostics is wrapped by the error [Result.Err] returns when the run
// found problems in the templates or stylesheets. Test for it with errors.Is.
var ErrDiagnostics = errors.New("oneui: the templates have errors")

// Diagnostic is one problem found in a source file. It is an error value (its
// text is file:line:col: ID: message, the form editors and compilers parse),
// and a diagnostic of [Result.Warnings] has Warning set: it does not stop
// generation, but it still names something to fix.
type Diagnostic struct {
	// ID is the stable identifier, OUI0001 and up. The set only grows. It is
	// empty for a Go syntax error in a source file.
	ID string
	// File is the .html or .css file, the Go file for a syntax error, or
	// "source" for a problem in the Go declarations that has no position.
	File string
	// Line and Col are 1-based, or 0 when the problem has no position.
	Line, Col int
	// Msg says what is wrong and what to do about it.
	Msg string
	// Warning is true for a diagnostic that does not stop generation (it is
	// in [Result.Warnings], not [Result.Diagnostics]). A tool that prints
	// both lists can tell them apart by it.
	Warning bool
}

// Error implements error. It has a value receiver, so both a Diagnostic and a
// *Diagnostic are errors.
func (d Diagnostic) Error() string {
	return compiler.Diagnostic{ID: d.ID, File: d.File, Line: d.Line, Col: d.Col, Msg: d.Msg}.Error()
}

func fromCompiler(ds []compiler.Diagnostic, warning bool) []Diagnostic {
	out := make([]Diagnostic, len(ds))
	for i, d := range ds {
		out[i] = Diagnostic{ID: d.ID, File: d.File, Line: d.Line, Col: d.Col, Msg: d.Msg, Warning: warning}
	}
	return out
}

// Library is a package whose components the templates may use by name.
type Library struct {
	// Dir is the directory of its files in Input.Files.
	Dir string
	// ImportPath is the Go import path the generated code imports it as.
	ImportPath string
	// TypesOnly makes the package a source of Go types only: a component
	// struct or field may name its structs and named types (pkg.Block,
	// *pkg.Block), but its components cannot be used as tags.
	TypesOnly bool
}

// Input is everything one generate run needs. Files are keyed by
// slash-separated path; Go sources, templates (.html) and stylesheets (.css)
// are all in it.
type Input struct {
	Files map[string]string
	// Dir is the directory of the package to generate, "" for the root of Files.
	Dir string
	// ImportPath is the import path of that package, used for scope identifiers.
	ImportPath string
	// Libraries are the referenced packages whose components templates may use.
	Libraries []Library
	// RuntimeImport is the import path of the module the generated code
	// imports. The default is "recursiveai.org/go/oneui".
	RuntimeImport string
	// Strict makes errors of the warnings for constructs that earlier versions
	// accepted: CSS values and pseudo-element rules that would not apply, sizes
	// a canvas ignores and stray template directives. The default is false: they
	// are reported in Result.Warnings.
	Strict bool
	// StrictTemplates reports an .html file that has no component of its name
	// (OUI0001), to catch a misspelt name. The default is false: such a file is
	// not a template, so plain HTML files may sit in the package. Strict does
	// not set it.
	StrictTemplates bool
}

// Result is the outcome of Generate.
type Result struct {
	// Diagnostics lists every problem, sorted by file, line, column and id.
	// When there is any, Files is empty.
	Diagnostics []Diagnostic
	// Warnings lists the problems that do not stop generation (OUI0084, a slot
	// a typed element does not declare), sorted like Diagnostics, each with
	// [Diagnostic.Warning] set. Files is written when there are only warnings.
	// [Result.HasErrors] and [Result.Err] ignore them, so a caller that
	// reports problems must print Warnings too, as `oneui generate` does.
	Warnings []Diagnostic
	// Files maps the generated file names (relative to Input.Dir) to their contents.
	Files map[string][]byte
}

// HasErrors reports whether there is any diagnostic. Warnings do not count.
func (r *Result) HasErrors() bool { return len(r.Diagnostics) > 0 }

// Err returns nil when the run found no problem, and otherwise an error
// joining every [Diagnostic], in order, that wraps [ErrDiagnostics]. Each
// diagnostic is reachable with errors.As.
func (r *Result) Err() error {
	if len(r.Diagnostics) == 0 {
		return nil
	}
	errs := make([]error, 0, len(r.Diagnostics)+1)
	errs = append(errs, ErrDiagnostics)
	for i := range r.Diagnostics {
		errs = append(errs, &r.Diagnostics[i])
	}
	return errors.Join(errs...)
}

// Generate checks the templates of one package and, when they are clean,
// generates their Go code. It never panics on bad input. Problems in the
// templates and stylesheets are diagnostics in the result (see [Result.Err]);
// a Go source file that does not parse is returned as a *[Diagnostic] error
// with an empty ID and the position of the syntax error.
func Generate(in Input) (*Result, error) {
	r, err := compiler.Generate(toCompiler(in))
	if err != nil {
		var d *compiler.Diagnostic
		if errors.As(err, &d) {
			return nil, &Diagnostic{ID: d.ID, File: d.File, Line: d.Line, Col: d.Col, Msg: d.Msg}
		}
		return nil, err
	}
	return &Result{Diagnostics: fromCompiler(r.Diagnostics, false), Warnings: fromCompiler(r.Warnings, true), Files: r.Files}, nil
}

func toCompiler(in Input) compiler.Input {
	out := compiler.Input{Files: in.Files, Dir: in.Dir, ImportPath: in.ImportPath, RuntimeImport: in.RuntimeImport, Strict: in.Strict, StrictTemplates: in.StrictTemplates}
	for _, l := range in.Libraries {
		out.Libraries = append(out.Libraries, compiler.Library(l))
	}
	return out
}

// Package reload swaps the template of a running component without restarting the program, for
// debug builds.
//
// A program built with the oneui_reload tag does not run the compiled builders that
// `oneui generate` writes. The generated code hands each component's Build and Update to this
// package, which keeps the package's sources, checks a reloaded template against them with the
// generator's own checker, and builds the checked template by interpreting it. The result is the
// same document the compiled builder makes.
//
// Reload follows what the templates can express. A template that compiles and uses only
// expressions, handlers and components the build already has is Applied in place: the component
// keeps its state, and elements that are still there keep their nodes, so typed text, focus and
// scroll position stay. A template that uses a new expression, handler or component needs a
// rebuild of the program (NeedsRebuild), and a template that does not compile is Rejected; in both
// cases the running component is left as it was.
//
// Everything here runs on the goroutine that owns the component's [oneui.Context].
package reloadimpl

import (
	"embed"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"sync"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/compiler"
)

// Package describes one Go package of components for template reload. Generated code registers it
// from an init function; it is not written by hand.
type Package struct {
	// ImportPath is the package's import path.
	ImportPath string
	// Files holds the package's own Go sources, templates and stylesheets, by file name.
	Files embed.FS
	// Libraries lists the import paths of the packages whose components the templates use.
	Libraries []string
	// TypeSources are the Go sources of packages the templates take types from (a list of
	// pkg.Block in a field), dependencies first. Reload checks templates against them.
	TypeSources []TypeSource
	// Components creates a component of the package by type name.
	Components map[string]func() oneui.Component
	// Consts holds the package-level constants templates may name.
	Consts map[string]any
	// Methods holds the unexported methods of the package's components as method expressions,
	// keyed "Type.name". Reflection cannot call an unexported method, and templates may name one
	// as a handler.
	Methods map[string]any
}

// TypeSource is the Go source of one package that only supplies types.
type TypeSource struct {
	ImportPath string
	// Files maps file names to the text of the package's Go files.
	Files map[string]string
}

// hidden holds the registered unexported methods: receiver type, then method name.
var hidden = map[reflect.Type]map[string]reflect.Value{}

// hiddenMethod binds the registered unexported method name to the receiver v, or returns the zero
// Value when there is none.
func hiddenMethod(v reflect.Value, name string) reflect.Value {
	mu.Lock()
	fn, ok := hidden[v.Type()][name]
	mu.Unlock()
	if !ok {
		return reflect.Value{}
	}
	ft := fn.Type()
	in := make([]reflect.Type, 0, ft.NumIn()-1)
	for i := 1; i < ft.NumIn(); i++ {
		in = append(in, ft.In(i))
	}
	out := make([]reflect.Type, ft.NumOut())
	for i := range out {
		out[i] = ft.Out(i)
	}
	bound := reflect.FuncOf(in, out, ft.IsVariadic())
	return reflect.MakeFunc(bound, func(args []reflect.Value) []reflect.Value {
		if ft.IsVariadic() {
			return fn.CallSlice(append([]reflect.Value{v}, args...))
		}
		return fn.Call(append([]reflect.Value{v}, args...))
	})
}

var (
	mu       sync.Mutex
	packages = map[string]*pkgState{}
)

type pkgState struct {
	Package
	// texts is the current text of each template and stylesheet, by file name.
	texts map[string]string
	// orig is the analysis of the build's own templates: what the compiled program can do.
	defs map[string]*compDef
	err  error
	done bool
}

// Register makes a package of components known to template reload.
func Register(p Package) {
	mu.Lock()
	defer mu.Unlock()
	st := &pkgState{Package: p}
	for key, f := range p.Methods {
		fv := reflect.ValueOf(f)
		if fv.Kind() != reflect.Func || fv.Type().NumIn() == 0 {
			continue
		}
		rt := fv.Type().In(0)
		if hidden[rt] == nil {
			hidden[rt] = map[string]reflect.Value{}
		}
		hidden[rt][key[strings.LastIndexByte(key, '.')+1:]] = fv
	}
	packages[p.ImportPath] = st
	// reflect reports the path of a main package as "main", not its import path, so a program's own
	// components would never be found. Register the package under the path its types report as well.
	for _, mk := range p.Components {
		t := reflect.TypeOf(mk())
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if rp := t.PkgPath(); rp != "" && rp != p.ImportPath {
			packages[rp] = st
		}
		break
	}
}

// Available reports whether template reload is present in this program. It is true for every
// program that links this package with the oneui_reload tag, which is what makes the generated
// code register components here.
func Available() bool {
	mu.Lock()
	defer mu.Unlock()
	return len(packages) > 0
}

// compDef is one component's checked template and the live instances built from it.
type compDef struct {
	pkg  *pkgState
	name string
	file string // Name.html
	comp *compiler.Component
	ir   compiler.Block
	// origin lists what the compiled build contains.
	origin origin
	live   []*instance
}

// origin is the set of expressions, handlers and components the build has.
type origin struct {
	exprs    map[string]bool
	stmts    map[string]bool
	handlers map[string]bool
	comps    map[string]bool
}

// load reads the package's files and checks its templates once.
func (p *pkgState) load() error {
	if p.done {
		return p.err
	}
	p.done = true
	p.texts = map[string]string{}
	err := fs.WalkDir(p.Files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := p.Files.ReadFile(name)
		if err != nil {
			return err
		}
		p.texts[name] = string(b)
		return nil
	})
	if err != nil {
		p.err = err
		return err
	}
	a, err := p.analyze(nil)
	if err != nil {
		p.err = err
		return err
	}
	if len(a.Diagnostics) > 0 {
		p.err = fmt.Errorf("reload: the package's own templates do not check: %s", a.Diagnostics[0].Error())
		return p.err
	}
	p.defs = map[string]*compDef{}
	for _, c := range a.Components {
		d := &compDef{pkg: p, name: c.Name, file: c.Name + ".html", comp: c, ir: c.Body()}
		d.origin = collect(d.ir)
		p.defs[c.Name] = d
	}
	return nil
}

// analyze runs the generator's checker over the package's sources, with the given templates
// replacing the current ones.
func (p *pkgState) analyze(replace map[string]string) (*compiler.Analysis, error) {
	in := compiler.Input{Files: map[string]string{}, ImportPath: p.ImportPath}
	for n, t := range p.texts {
		in.Files[n] = t
	}
	for n, t := range replace {
		in.Files[n] = t
	}
	for i, ts := range p.TypeSources {
		dir := fmt.Sprintf("typ%d", i)
		for n, t := range ts.Files {
			in.Files[dir+"/"+n] = t
		}
		in.Libraries = append(in.Libraries, compiler.Library{Dir: dir, ImportPath: ts.ImportPath, TypesOnly: true})
	}
	for i, path := range p.Libraries {
		lib, ok := packages[path]
		if !ok {
			continue
		}
		if err := lib.readTexts(); err != nil {
			return nil, err
		}
		dir := fmt.Sprintf("lib%d", i)
		for n, t := range lib.texts {
			in.Files[dir+"/"+n] = t
		}
		in.Libraries = append(in.Libraries, compiler.Library{Dir: dir, ImportPath: path})
	}
	return compiler.Analyze(in)
}

func (p *pkgState) readTexts() error {
	if p.texts != nil {
		return nil
	}
	p.texts = map[string]string{}
	return fs.WalkDir(p.Files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := p.Files.ReadFile(name)
		if err == nil {
			p.texts[name] = string(b)
		}
		return err
	})
}

// defOf finds the definition of the component c, built from the template named name.
func defOf(c oneui.Component, name string) (*compDef, error) {
	t := reflect.TypeOf(c)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	mu.Lock()
	defer mu.Unlock()
	p, ok := packages[t.PkgPath()]
	if !ok {
		return nil, fmt.Errorf("reload: package %s is not registered: its generated reload_oneui.go was not built in (run `oneui generate` again and build with -tags oneui_reload)", t.PkgPath())
	}
	if err := p.load(); err != nil {
		return nil, err
	}
	d, ok := p.defs[name]
	if !ok {
		return nil, fmt.Errorf("reload: %s has no template", name)
	}
	return d, nil
}

func typeName(c oneui.Component) string {
	t := reflect.TypeOf(c)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

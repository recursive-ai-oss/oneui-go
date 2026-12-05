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
package reload

import (
	"embed"
	"fmt"
	"io/fs"
	"reflect"
	"sort"
	"strings"
	"sync"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/gen"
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
	// Components creates a component of the package by type name.
	Components map[string]func() oneui.Component
	// Consts holds the package-level constants templates may name.
	Consts map[string]any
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
	packages[p.ImportPath] = &pkgState{Package: p}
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
	comp *gen.Component
	ir   gen.Block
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
		p.err = fmt.Errorf("reload: the package's own templates do not check: %s", a.Diagnostics[0])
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
func (p *pkgState) analyze(replace map[string]string) (*gen.Analysis, error) {
	in := gen.Input{Files: map[string]string{}, ImportPath: p.ImportPath}
	for n, t := range p.texts {
		in.Files[n] = t
	}
	for n, t := range replace {
		in.Files[n] = t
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
		in.Libraries = append(in.Libraries, gen.Library{Dir: dir, ImportPath: path})
	}
	return gen.Analyze(in)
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
		return nil, fmt.Errorf("reload: package %s is not registered", t.PkgPath())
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

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func typeName(c oneui.Component) string {
	t := reflect.TypeOf(c)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

func trimHTML(f string) string { return strings.TrimSuffix(f, ".html") }

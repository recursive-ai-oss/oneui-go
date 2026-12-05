// Package gen compiles component templates and scoped stylesheets into Go.
//
// A component is a Go struct that embeds oneui.Base, an HTML template
// with the same name (Counter.html) and an optional stylesheet (Counter.css).
// Generate checks every name in the template against the struct and writes
// plain Go that creates the nodes and updates only the nodes bound to state
// that changed. Problems are reported as diagnostics with a stable OUI
// identifier and a file:line:col position.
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
package gen

import (
	"fmt"
	"hash/fnv"
	"path"
	"sort"
	"strings"

	"recursiveai.org/go/oneui/template"
)

// Diagnostic is one problem found in a source file. Line and Col are
// 1-based, or 0 for a problem in a Go source file (File is "source").
type Diagnostic struct {
	ID       string // OUI0001 ... OUI0110
	File     string // the .html or .css file, or "source"
	Line     int
	Col      int
	Severity string // "error"
	Message  string
}

// String formats the diagnostic as file:line:col: ID: message.
func (d Diagnostic) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", d.File, d.Line, d.Col, d.ID, d.Message)
}

// Library is a package whose components the templates may use by name.
type Library struct {
	// Dir is the directory of its files in Input.Files.
	Dir string
	// ImportPath is the Go import path the generated code imports it as.
	ImportPath string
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
	// RuntimeImport is the import path of the runtime the generated code calls.
	// The default is "recursiveai.org/go/oneui".
	RuntimeImport string
}

// Result is the outcome of Generate.
type Result struct {
	// Diagnostics lists every problem, sorted by file, line, column and id. When any has
	// Severity "error", Files is empty.
	Diagnostics []Diagnostic
	// Files maps the generated file names (relative to Input.Dir) to their contents.
	Files map[string][]byte
}

// HasErrors reports whether any diagnostic is an error.
func (r *Result) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

type generator struct {
	in    Input
	main  *Package
	libs  []*Package
	diags []Diagnostic
	seen  map[Diagnostic]bool
	tpl   map[*Component]*parsedTemplate
}

type parsedTemplate struct {
	file  string
	src   string
	lines []int
	tree  *template.Template
	css   string // stylesheet source, "" when none
	cssF  string
}

func (g *generator) add(d Diagnostic) {
	if g.seen[d] {
		return
	}
	g.seen[d] = true
	g.diags = append(g.diags, d)
}

type lookupStatus int

const (
	lookupOK lookupStatus = iota
	lookupMissing
	lookupAmbiguous
)

// lookup finds a component by tag name: the package's own first, then the libraries.
func (g *generator) lookup(p *Package, name string) (*Component, lookupStatus) {
	if c, ok := p.Comps[name]; ok && !p.Dups[name] {
		return c, lookupOK
	}
	var found *Component
	for _, l := range g.libs {
		if c, ok := l.Comps[name]; ok {
			if found != nil {
				return nil, lookupAmbiguous
			}
			found = c
		}
	}
	if found == nil {
		return nil, lookupMissing
	}
	return found, lookupOK
}

// Generate checks the templates of one package and, when they are clean, generates their Go code.
// It never panics on bad input: problems are diagnostics, and a Go source file that does not
// parse is returned as an error.
func Generate(in Input) (*Result, error) {
	g, main, err := analyze(in)
	if err != nil {
		return nil, err
	}
	res := &Result{Files: map[string][]byte{}}
	res.Diagnostics = g.diags
	if !res.HasErrors() {
		if err := g.emit(res, main); err != nil {
			return res, err
		}
	}
	return res, nil
}

// Analysis is the checked form of a package: its diagnostics and, for every component with a
// template, the template compiled to the IR that the generator turns into Go and that template
// reload interprets.
type Analysis struct {
	// Diagnostics lists every problem, sorted like [Result.Diagnostics].
	Diagnostics []Diagnostic
	// Components are the package's components that have a template, by name order.
	Components []*Component
}

// Analyze checks the templates of one package like [Generate], but generates nothing. It is for
// tools that act on the checked template, such as template reload.
func Analyze(in Input) (*Analysis, error) {
	g, main, err := analyze(in)
	if err != nil {
		return nil, err
	}
	a := &Analysis{Diagnostics: g.diags}
	for _, c := range main {
		if g.tpl[c].tree != nil {
			a.Components = append(a.Components, c)
		}
	}
	return a, nil
}

func analyze(in Input) (*generator, []*Component, error) {
	g := &generator{in: in, seen: map[Diagnostic]bool{}, tpl: map[*Component]*parsedTemplate{}}
	byDir := map[string]map[string]string{}
	for p, c := range in.Files {
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !strings.HasSuffix(p, "_oneui.go") {
			d := path.Dir(p)
			if d == "." {
				d = ""
			}
			if byDir[d] == nil {
				byDir[d] = map[string]string{}
			}
			byDir[d][path.Base(p)] = c
		}
	}
	var err error
	g.main, err = loadPackage(in.Dir, in.ImportPath, byDir[in.Dir])
	if err != nil {
		return nil, nil, fmt.Errorf("oneui: %w", err)
	}
	for _, l := range in.Libraries {
		p, err := loadPackage(l.Dir, l.ImportPath, byDir[l.Dir])
		if err != nil {
			return nil, nil, fmt.Errorf("oneui: %w", err)
		}
		g.libs = append(g.libs, p)
		g.loadTemplates(p, false)
	}
	main := g.loadTemplates(g.main, true)
	for _, c := range main {
		g.checkComponent(c)
	}
	sort.Slice(g.diags, func(i, j int) bool {
		a, b := g.diags[i], g.diags[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		return a.ID < b.ID
	})
	return g, main, nil
}

// loadTemplates matches templates to component structs, reports OUI0001 to OUI0003, parses the
// templates and records slot names. report is true for the package being generated.
func (g *generator) loadTemplates(p *Package, report bool) []*Component {
	var names []string
	for f := range g.in.Files {
		if path.Dir(f) == dirKey(p.Dir) && strings.HasSuffix(f, ".html") {
			names = append(names, strings.TrimSuffix(path.Base(f), ".html"))
		}
	}
	sort.Strings(names)
	var out []*Component
	for _, name := range names {
		file := path.Join(p.Dir, name+".html")
		src := g.in.Files[file]
		display := g.display(p, name+".html")
		pt := &parsedTemplate{file: display, src: src, lines: template.LineStarts(src)}
		tree, perr := template.Parse(src)
		if perr == nil {
			pt.tree = tree
		}
		// the anchor of class-shape diagnostics reported against the template: its first node
		first := template.Pos{Line: 1, Col: 1}
		if tree != nil && len(tree.Children) > 0 {
			switch n := tree.Children[0].(type) {
			case *template.Element:
				first = n.Pos
			case *template.Text:
				first = n.Pos
			}
		}
		shapeDiag := func(id, msg string, inSource bool) {
			if !report {
				return
			}
			if inSource {
				g.add(Diagnostic{ID: id, File: "source", Severity: "error", Message: msg})
				return
			}
			g.add(Diagnostic{ID: id, File: display, Line: first.Line, Col: first.Col, Severity: "error", Message: msg})
		}
		sh, declared := p.Shapes[name]
		switch {
		case p.Dups[name]:
			shapeDiag("OUI0002", fmt.Sprintf("several types are named %s; keep one next to %s.html", name, name), false)
			continue
		case !declared && p.Nested[name]:
			shapeDiag("OUI0003", fmt.Sprintf("%s is declared inside a function; declare it at the top level", name), true)
			continue
		case !declared:
			shapeDiag("OUI0001", fmt.Sprintf("%s.html has no component: declare `type %s struct { oneui.Base }`", name, name), false)
			continue
		case sh.generic || !sh.isStruct || !sh.embedsComp:
			shapeDiag("OUI0003", fmt.Sprintf("%s must be a non-generic struct type that embeds oneui.Base", name), true)
			continue
		}
		c := p.Comps[name]
		if c == nil {
			continue
		}
		c.HasTemplate = true
		if perr != nil {
			if report {
				g.add(Diagnostic{ID: perr.ID, File: display, Line: perr.Pos.Line, Col: perr.Pos.Col, Severity: "error", Message: perr.Msg})
			}
		} else {
			c.Slots = collectSlots(tree.Children, nil)
		}
		if css, ok := g.in.Files[path.Join(p.Dir, name+".css")]; ok {
			pt.css, pt.cssF = css, g.display(p, name+".css")
		}
		g.tpl[c] = pt
		out = append(out, c)
	}
	for _, c := range p.Comps {
		if !c.HasTemplate {
			c.Hand = true
		}
	}
	return out
}

func dirKey(d string) string {
	if d == "" {
		return "."
	}
	return d
}

// display is the file name reported in a diagnostic: relative to the generated package for the
// package itself and to its root for a library.
func (g *generator) display(p *Package, name string) string {
	if p == g.main {
		return name
	}
	return path.Join(p.Dir, name)
}

// collectSlots lists the slot names declared in a template, in order of first appearance.
func collectSlots(nodes []template.Node, acc []string) []string {
	for _, n := range nodes {
		el, ok := n.(*template.Element)
		if !ok {
			continue
		}
		if el.Tag == "slot" {
			name := ""
			if a, ok := el.Attr("name"); ok && len(a.Value) == 1 && a.Value[0].Expr == nil {
				name = a.Value[0].Lit
			}
			if !contains(acc, name) {
				acc = append(acc, name)
			}
		}
		acc = collectSlots(el.Children, acc)
	}
	return acc
}

// scopeID is the identifier in a component's data-oui-<id> scope attribute: a hash of the package
// path and the component name, so it is stable and differs between components.
func scopeID(importPath, dir, name string) string {
	h := fnv.New32a()
	h.Write([]byte(importPath + "\x00" + dir + "\x00" + name))
	return fmt.Sprintf("%08x", h.Sum32())
}

// checkComponent runs every check on one component of the generated package.
func (g *generator) checkComponent(c *Component) {
	pt := g.tpl[c]
	g.checkState(c)
	if pt.cssF != "" || pt.css != "" {
		g.checkCSS(c, pt)
	}
	if pt.tree == nil {
		return
	}
	k := &checker{g: g, comp: c, file: pt.file, src: pt.src, lines: pt.lines, scoped: pt.css != ""}
	c.body = k.block(pt.tree.Children)
}

// checkState reports OUI0005 for a state or param field that cannot be generated.
func (g *generator) checkState(c *Component) {
	n := 0
	bad := func(msg string) {
		g.add(Diagnostic{ID: "OUI0005", File: "source", Severity: "error", Message: msg})
	}
	for _, f := range c.Fields {
		if f.Role != RoleState && f.Role != RoleParam {
			continue
		}
		n++
		switch {
		case !f.Exported:
			bad(fmt.Sprintf("%s.%s is state but not exported; the generated setter and a parent need to reach it", c.Name, f.Name))
		case f.Type.Kind == KInvalid:
			bad(fmt.Sprintf("%s.%s has a type the generator cannot track: use bool, string, a number, a slice, a struct or func()", c.Name, f.Name))
		case c.Pkg.methods[c.Name+".Set"+f.Name]:
			bad(fmt.Sprintf("%s already declares Set%s, which the generator writes; remove it", c.Name, f.Name))
		}
	}
	if n > 63 {
		bad(fmt.Sprintf("%s has %d state and param fields; the limit is 63", c.Name, n))
	}
}

// checkCSS checks a component stylesheet and records its scoped text.
func (g *generator) checkCSS(c *Component, pt *parsedTemplate) {
	sheet, errs := template.ParseCSS(pt.css)
	for _, e := range errs {
		g.add(Diagnostic{ID: e.ID, File: pt.cssF, Line: e.Pos.Line, Col: e.Pos.Col, Severity: "error", Message: e.Msg})
	}
	var walk func(rs []*template.Rule, inFace bool)
	walk = func(rs []*template.Rule, inFace bool) {
		for _, r := range rs {
			if r.At == "font-face" {
				continue
			}
			for _, d := range r.Decls {
				id, msg := template.CheckDecl(d.Name, d.Value)
				switch id {
				case "OUI0101":
					g.add(Diagnostic{ID: id, File: pt.cssF, Line: d.Pos.Line, Col: d.Pos.Col, Severity: "error", Message: msg})
				case "OUI0102":
					g.add(Diagnostic{ID: id, File: pt.cssF, Line: d.ValuePos.Line, Col: d.ValuePos.Col, Severity: "error", Message: msg})
				}
			}
			walk(r.Rules, false)
		}
	}
	walk(sheet.Rules, false)
	c.scope = scopeID(c.Pkg.ImportPath, c.Pkg.Dir, c.Name)
	c.cssText = template.ScopeSheet(pt.css, sheet, "data-oui-"+c.scope)
}

// Package compiler is the checker and code generator behind package gen and
// template reload. It is internal: gen is the public face.
package compiler

import (
	"fmt"
	"hash/fnv"
	"path"
	"sort"
	"strings"

	"recursiveai.org/go/oneui/template"
)

// Diagnostic is one problem found in a source file. Line and Col are
// 1-based, or 0 for a problem in a Go source file that has no position
// (File is "source"). ID is empty for a Go syntax error.
type Diagnostic struct {
	ID   string // OUI0001 ... OUI0110
	File string // the .html or .css file, or "source"
	Line int
	Col  int
	Msg  string
	// Warn marks a warning whose ID is otherwise an error.
	Warn bool
	// Strict marks a warning that strict mode makes an error: a check added after
	// templates it rejects had already built.
	Strict bool
}

// Error formats the diagnostic as file:line:col: ID: message.
func (d Diagnostic) Error() string {
	if d.ID == "" {
		return fmt.Sprintf("%s:%d:%d: %s", d.File, d.Line, d.Col, d.Msg)
	}
	return fmt.Sprintf("%s:%d:%d: %s: %s", d.File, d.Line, d.Col, d.ID, d.Msg)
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
	// RuntimeImport is the import path of the runtime the generated code calls.
	// The default is "recursiveai.org/go/oneui".
	RuntimeImport string
	// Strict makes errors of the warnings added for templates that already built.
	Strict bool
	// StrictTemplates reports an .html file with no component (OUI0001).
	StrictTemplates bool
}

// Result is the outcome of Generate.
type Result struct {
	// Diagnostics lists every problem, sorted by file, line, column and id. When there is
	// any, Files is empty.
	Diagnostics []Diagnostic
	// Warnings are the diagnostics that do not stop generation (OUI0084), sorted like Diagnostics.
	Warnings []Diagnostic
	// Files maps the generated file names (relative to Input.Dir) to their contents.
	Files map[string][]byte
}

// isWarning says whether the diagnostic id is a warning: the generated code is still written.
func isWarning(id string) bool { return id == "OUI0084" }

// splitWarnings separates warnings from errors, keeping the order.
func splitWarnings(ds []Diagnostic, strict bool) (errs, warns []Diagnostic) {
	for _, d := range ds {
		if strict && d.Strict {
			d.Warn, d.Strict = false, false
			errs = append(errs, d)
		} else if d.Warn || isWarning(d.ID) {
			warns = append(warns, d)
		} else {
			errs = append(errs, d)
		}
	}
	return errs, warns
}

// HasErrors reports whether there is any diagnostic.
func (r *Result) HasErrors() bool { return len(r.Diagnostics) > 0 }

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

// markNew turns the diagnostics added since before into warnings that strict
// mode makes errors.
func (g *generator) markNew(before int) {
	for i := before; i < len(g.diags); i++ {
		g.diags[i].Warn, g.diags[i].Strict = true, true
	}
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
		if l.typesOnly {
			continue
		}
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
// parse is returned as a *Diagnostic error.
func Generate(in Input) (*Result, error) {
	g, main, err := analyze(in)
	if err != nil {
		return nil, err
	}
	res := &Result{Files: map[string][]byte{}}
	res.Diagnostics, res.Warnings = splitWarnings(g.diags, in.Strict)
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
	// Warnings are the diagnostics that do not reject the template.
	Warnings []Diagnostic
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
	a := &Analysis{}
	a.Diagnostics, a.Warnings = splitWarnings(g.diags, in.Strict)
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
	// Libraries load first, so that the types they declare can be named in the other packages.
	for _, l := range in.Libraries {
		p, err := loadPackage(l.Dir, l.ImportPath, byDir[l.Dir], g.libs...)
		if err != nil {
			return nil, nil, err
		}
		p.typesOnly = l.TypesOnly
		g.libs = append(g.libs, p)
		if !l.TypesOnly {
			g.loadTemplates(p, false)
		}
	}
	var err error
	g.main, err = loadPackage(in.Dir, in.ImportPath, byDir[in.Dir], g.libs...)
	if err != nil {
		return nil, nil, err
	}
	for _, msg := range g.main.ProxyErrs {
		g.add(Diagnostic{ID: "OUI0080", File: "source", Msg: msg})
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
				g.add(Diagnostic{ID: id, File: "source", Msg: msg})
				return
			}
			g.add(Diagnostic{ID: id, File: display, Line: first.Line, Col: first.Col, Msg: msg})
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
			// Not a template: a plain HTML file may sit in the package.
			if g.in.StrictTemplates {
				shapeDiag("OUI0001", fmt.Sprintf("%s.html has no component: declare `type %s struct { oneui.Base }`", name, name), false)
			}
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
		if report {
			g.checkDirectives(display, src)
		}
		if perr != nil {
			if report {
				for _, e := range template.Errors(perr) {
					g.add(Diagnostic{ID: e.ID, File: display, Line: e.Line, Col: e.Col, Msg: e.Msg})
				}
			}
		} else {
			c.Slots = collectSlots(tree.Children, nil)
			if el := forwardTarget(tree.Children); el != nil {
				c.ForwardTag = el.Tag
				if a, ok := el.Attr("type"); ok && len(a.Value) == 1 && a.Value[0].Expr == nil {
					c.ForwardType = a.Value[0].Lit
				}
			}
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

// checkDirectives reports OUI0085 for each line at the top of a template that is an "@word"
// directive of another template language, which would otherwise be shown as page text. Blank
// lines and the other directive lines around it are still the top of the template.
func (g *generator) checkDirectives(file, src string) {
	rest := strings.TrimPrefix(src, "\uFEFF")
	for line := 1; rest != ""; line++ {
		var text string
		text, rest, _ = strings.Cut(rest, "\n")
		t := strings.TrimLeft(text, " \t\r\f")
		if strings.TrimSpace(t) == "" {
			continue
		}
		if len(t) < 2 || t[0] != '@' || !(t[1] >= 'a' && t[1] <= 'z' || t[1] >= 'A' && t[1] <= 'Z') {
			return
		}
		g.add(Diagnostic{ID: "OUI0085", Warn: true, Strict: true, File: file, Line: line, Col: len(text) - len(t) + 1,
			Msg: "templates take no @ directives, the line would be shown as text: delete it (components come from the imports of the component package), or write &#64; for a literal @"})
	}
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

// forwardTarget is the first plain HTML element, in document order, that carries forward-attrs.
// Misplaced markers are reported when the template is checked (OUI0088).
func forwardTarget(nodes []template.Node) *template.Element {
	for _, n := range nodes {
		el, ok := n.(*template.Element)
		if !ok || el.Tag == "svg" || isEach(el) {
			continue
		}
		if _, marked := el.Attr("forward-attrs"); marked && htmlElements[el.Tag] != nil {
			return el
		}
		if found := forwardTarget(el.Children); found != nil {
			return found
		}
	}
	return nil
}

func isEach(el *template.Element) bool {
	_, ok := el.Attr("each")
	return el.Tag == "template" && ok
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
		g.add(Diagnostic{ID: "OUI0005", File: "source", Msg: msg})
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
	sheet, perr := template.ParseCSS(pt.css)
	for _, e := range template.Errors(perr) {
		g.add(Diagnostic{ID: e.ID, File: pt.cssF, Line: e.Line, Col: e.Col, Msg: e.Msg})
	}
	at := func(id string, pos template.Pos, msg string) {
		g.add(Diagnostic{ID: id, File: pt.cssF, Line: pos.Line, Col: pos.Col, Msg: msg})
	}
	var walk func(rs []*template.Rule)
	walk = func(rs []*template.Rule) {
		for _, r := range rs {
			// These hold descriptors, not properties.
			if r.At == "font-face" || r.At == "property" || r.At == "counter-style" {
				continue
			}
			for _, d := range r.Decls {
				switch id, msg := template.CheckDecl(d.Name, d.Value); id {
				case "OUI0101":
					at(id, d.Pos, msg)
				case "OUI0102":
					at(id, d.ValuePos, msg)
				default:
					if id, msg := template.CheckValue(d.Name, d.Value); id != "" {
						before := len(g.diags)
						at(id, d.ValuePos, msg)
						g.markNew(before)
					}
				}
			}
			walk(r.Rules)
		}
	}
	walk(sheet.Rules)
	if perr == nil {
		for _, e := range template.Lint(pt.css, sheet) {
			before := len(g.diags)
			at(e.ID, template.Pos{Line: e.Line, Col: e.Col}, e.Msg)
			g.markNew(before)
		}
	}
	c.scope = scopeID(c.Pkg.ImportPath, c.Pkg.Dir, c.Name)
	c.cssText = template.ScopeSheet(pt.css, sheet, "data-oui-"+c.scope)
}

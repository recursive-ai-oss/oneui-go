package reloadimpl

import (
	"fmt"
	"sort"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/compiler"
	"recursiveai.org/go/oneui/template"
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
func (s Status) String() string {
	switch s {
	case Applied:
		return "Applied"
	case NeedsRebuild:
		return "NeedsRebuild"
	case Rejected:
		return "Rejected"
	}
	return "Status(?)"
}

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
	Diagnostics []compiler.Diagnostic
	// Causes are the places that need a rebuild, in source order, with NeedsRebuild.
	Causes []Cause
}

// structural reports the diagnostics that mean the template itself is malformed. The others name
// something the build does not know (a field, method or component), which a rebuild can fix.
func structural(id string) bool {
	switch id {
	case "OUI0004", "OUI0010", "OUI0011", "OUI0012", "OUI0013", "OUI0014", "OUI0015",
		"OUI0020", "OUI0040", "OUI0050", "OUI0051", "OUI0052", "OUI0080":
		return true
	}
	return false
}

// Template replaces the template of c's component with text and updates every live instance of it.
// The component is found from c's type, and the template is the one named like the type
// (Counter.html for a Counter). Errors in text are results, not errors; the error is for a program
// without registered components or an instance that is not mounted.
func Template(c oneui.Component, text string) (Result, error) {
	d, err := defOf(c, typeName(c))
	if err != nil {
		return Result{}, err
	}
	a, err := d.pkg.analyze(map[string]string{d.file: text})
	if err != nil {
		return Result{}, err
	}
	var diags []compiler.Diagnostic
	for _, g := range a.Diagnostics {
		if g.File == d.file {
			diags = append(diags, g)
		}
	}
	var res Result
	for _, g := range diags {
		if structural(g.ID) {
			res.Status = Rejected
			res.Diagnostics = diags
			return res, nil
		}
	}
	if len(diags) > 0 {
		res.Status = NeedsRebuild
		for _, g := range diags {
			res.Causes = append(res.Causes, Cause{File: d.file, Line: g.Line, Col: g.Col})
		}
		return res, nil
	}
	var nc *compiler.Component
	for _, x := range a.Components {
		if x.Name == d.name {
			nc = x
		}
	}
	if nc == nil {
		return Result{}, fmt.Errorf("reload: the new text of %s has no template", d.file)
	}
	for _, p := range needs(nc.Body(), d.origin) {
		res.Causes = append(res.Causes, Cause{File: d.file, Line: p.Line, Col: p.Col})
	}
	if len(res.Causes) > 0 {
		sort.SliceStable(res.Causes, func(i, j int) bool {
			a, b := res.Causes[i], res.Causes[j]
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			return a.Col < b.Col
		})
		res.Status = NeedsRebuild
		return res, nil
	}
	d.pkg.texts[d.file] = text
	d.comp, d.ir = nc, nc.Body()
	for _, in := range d.live {
		in.rebuild()
	}
	return Result{Status: Applied}, nil
}

// walker visits every expression, statement list, handler and child of a checked template.
type walker struct {
	expr    func(*compiler.Expr)
	stmts   func(*compiler.Stmts)
	handler func(*compiler.Listener)
	child   func(*compiler.Child)
}

func (w *walker) parts(ps []compiler.IPart) {
	for _, p := range ps {
		if p.Expr != nil && w.expr != nil {
			w.expr(p.Expr)
		}
	}
}

func (w *walker) block(b compiler.Block) {
	for _, it := range b {
		switch it := it.(type) {
		case *compiler.BoundText:
			w.parts(it.Parts)
		case *compiler.Elem:
			for _, a := range it.Attrs {
				w.parts(a.Parts)
			}
			for _, c := range it.Classes {
				w.expr1(c.Cond)
			}
			for _, s := range it.Styles {
				w.expr1(s.Expr)
			}
			for _, l := range it.Listen {
				if w.handler != nil {
					w.handler(l)
				}
				if l.Inline != nil && w.stmts != nil {
					w.stmts(l.Inline)
				}
			}
			for _, t := range it.Binds {
				w.expr1(t.Target)
			}
			w.block(it.Children)
		case *compiler.If:
			for _, br := range it.Branches {
				w.expr1(br.Cond)
				w.block(br.Body)
			}
			w.block(it.Else)
		case *compiler.Each:
			w.expr1(it.List)
			w.expr1(it.Key)
			w.block(it.Body)
		case *compiler.Global:
			for _, l := range it.Listen {
				if w.handler != nil {
					w.handler(l)
				}
				if l.Inline != nil && w.stmts != nil {
					w.stmts(l.Inline)
				}
			}
		case *compiler.Child:
			if w.child != nil {
				w.child(it)
			}
			for _, p := range it.Params {
				w.expr1(p.Expr)
				w.parts(p.Parts)
				if p.Callback != nil && w.stmts != nil {
					w.stmts(p.Callback)
				}
			}
			for _, s := range it.Slots {
				w.block(s.Body)
			}
			if it.Forward != nil {
				w.block(compiler.Block{it.Forward})
			}
		case *compiler.Slot:
			w.block(it.Fallback)
		}
	}
}

func (w *walker) expr1(x *compiler.Expr) {
	if x != nil && w.expr != nil {
		w.expr(x)
	}
}

// collect lists what a checked template contains.
func collect(b compiler.Block) origin {
	o := origin{exprs: map[string]bool{}, stmts: map[string]bool{}, handlers: map[string]bool{}, comps: map[string]bool{}}
	w := &walker{
		expr:  func(x *compiler.Expr) { o.exprs[x.Src] = true },
		stmts: func(s *compiler.Stmts) { o.stmts[s.Src] = true },
		handler: func(l *compiler.Listener) {
			if l.Method != nil {
				o.handlers[l.Method.Name] = true
			}
		},
		child: func(c *compiler.Child) { o.comps[c.Comp.Name] = true },
	}
	w.block(b)
	return o
}

// needs lists the places in a checked template that the build cannot produce.
func needs(b compiler.Block, o origin) []template.Pos {
	var out []template.Pos
	w := &walker{
		expr: func(x *compiler.Expr) {
			if !o.exprs[x.Src] {
				out = append(out, x.Start)
			}
		},
		stmts: func(s *compiler.Stmts) {
			if !o.stmts[s.Src] {
				out = append(out, s.Pos)
			}
		},
		handler: func(l *compiler.Listener) {
			if l.Method != nil && !o.handlers[l.Method.Name] {
				out = append(out, l.Pos)
			}
		},
		child: func(c *compiler.Child) {
			if !o.comps[c.Comp.Name] {
				out = append(out, c.Pos)
			}
		},
	}
	w.block(b)
	return out
}

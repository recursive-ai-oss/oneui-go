package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"strings"

	"recursiveai.org/go/oneui/template"
)

// scope holds the row variables of the enclosing each blocks and callbacks.
type scope struct {
	parent *scope
	vars   map[string]*Type
	kind   Use
}

func (s *scope) find(name string) (*Type, Use, bool) {
	for ; s != nil; s = s.parent {
		if t, ok := s.vars[name]; ok {
			return t, s.kind, true
		}
	}
	return nil, 0, false
}

// checker checks one template file against its component.
type checker struct {
	g     *generator
	comp  *Component
	file  string
	src   string
	lines []int
	sc    *scope
	svg   bool
	// scoped is true when the component has a stylesheet: its elements carry the scope attribute.
	scoped bool
	// custom is true while the attributes of a custom element are checked.
	custom bool
	// forwarded is true once the template has its forward-attrs element.
	forwarded bool
	// rows counts the each blocks around the node being checked.
	rows int
	// into names the element of another component whose caller attributes are being checked, and
	// intoType is that element's static type; into is empty otherwise.
	into, intoType string
	// global is "window" or "document" while the listeners of that element are checked.
	global string
	// proxy is the typed description of the custom element whose attributes are checked.
	proxy *Proxy
}

func (k *checker) diag(id string, off int, format string, args ...any) {
	p := template.PosAt(k.src, k.lines, off)
	k.g.add(Diagnostic{ID: id, File: k.file, Line: p.Line, Col: p.Col, Msg: fmt.Sprintf(format, args...)})
}

func (k *checker) diagPos(id string, p template.Pos, format string, args ...any) {
	k.g.add(Diagnostic{ID: id, File: k.file, Line: p.Line, Col: p.Col, Msg: fmt.Sprintf(format, args...)})
}

// ---- expressions ------------------------------------------------------------------------------

// exprCtx is the state of typing one expression or statement list.
type exprCtx struct {
	fset  *token.FileSet
	base  int // file offset that fset offset 0 maps to
	uses  map[*ast.Ident]Use
	deps  uint64
	other bool
	rows  map[string]bool
	imps  map[string]bool
	event bool // `e` is in scope
	// evType is the type of `e` when the event has an argument of a known type; nil leaves it open.
	evType *Type
	// writes collects assignments to state, for statements
	writes map[ast.Stmt]*Write
}

func (k *checker) offOf(c *exprCtx, p token.Pos) int { return c.base + c.fset.Position(p).Offset }

// parseExpr parses {src} as a Go expression, reporting OUI0030. It returns nil on a syntax error.
func (k *checker) parseExpr(te *template.Expr) (ast.Expr, *exprCtx) {
	c := &exprCtx{fset: token.NewFileSet(), base: te.Start.Offset, uses: map[*ast.Ident]Use{}, rows: map[string]bool{}, imps: map[string]bool{}}
	n, err := parser.ParseExprFrom(c.fset, "", te.Src, parser.SkipObjectResolution)
	if err != nil {
		k.syntaxError(te, err, 0)
		return nil, c
	}
	return n, c
}

// syntaxError reports the first scanner error. An error at the end of the text means the expression
// is truncated and is anchored at the closing brace.
func (k *checker) syntaxError(te *template.Expr, err error, shift int) {
	msg := "not a valid Go expression"
	off := -1
	if el, ok := err.(scanner.ErrorList); ok && len(el) > 0 {
		msg = el[0].Msg
		off = el[0].Pos.Offset - shift
	}
	trimmed := len(strings.TrimRight(te.Src, " \t\r\n"))
	if off < 0 || off >= trimmed {
		k.diagPos("OUI0030", te.Close, "%s: %s", "invalid expression", msg)
		return
	}
	k.diag("OUI0030", te.Start.Offset+off, "invalid expression: %s", msg)
}

// typed parses and types a binding.
func (k *checker) typed(te *template.Expr) *Expr {
	n, c := k.parseExpr(te)
	x := &Expr{Src: te.Src, Start: te.Start, Rows: c.rows, Uses: c.uses, Imports: c.imps, Fset: c.fset}
	if n == nil {
		x.Type = &Type{Kind: KInvalid}
		return x
	}
	x.Node = n
	x.Type = k.typeOf(c, n)
	x.Deps, x.Other = c.deps, c.other
	// the start of the expression: where a type error is anchored
	return x
}

func (k *checker) errAt(c *exprCtx, n ast.Node, id, format string, args ...any) *Type {
	k.diag(id, k.offOf(c, n.Pos()), format, args...)
	return &Type{Kind: KInvalid}
}

func bad(t *Type) bool { return t == nil || t.Kind == KInvalid }

var builtinConv = map[string]Kind{"int": KInt, "int64": KInt64, "float32": KFloat32, "float64": KFloat64, "string": KString, "bool": KBool}

// pkgFuncs are the standard-library functions a binding may call, with their result kinds.
var pkgFuncs = map[string]Kind{
	"strings.ToUpper": KString, "strings.ToLower": KString, "strings.TrimSpace": KString, "strings.Repeat": KString,
	"strings.Join": KString, "strings.Title": KString, "strings.Contains": KBool, "strings.HasPrefix": KBool, "strings.HasSuffix": KBool,
	"strconv.Itoa": KString, "fmt.Sprintf": KString, "fmt.Sprint": KString,
	"math.Abs": KFloat64, "math.Max": KFloat64, "math.Min": KFloat64, "math.Floor": KFloat64, "math.Ceil": KFloat64, "math.Round": KFloat64,
}

func (k *checker) typeOf(c *exprCtx, e ast.Expr) *Type {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return k.typeOf(c, e.X)
	case *ast.BasicLit:
		switch e.Kind {
		case token.INT, token.CHAR:
			return &Type{Kind: KInt, Untyped: true}
		case token.FLOAT:
			return &Type{Kind: KFloat64, Untyped: true}
		case token.STRING:
			return &Type{Kind: KString, Untyped: true}
		}
		return k.errAt(c, e, "OUI0030", "unsupported literal")
	case *ast.Ident:
		return k.ident(c, e)
	case *ast.SelectorExpr:
		return k.selector(c, e)
	case *ast.IndexExpr:
		x := k.typeOf(c, e.X)
		i := k.typeOf(c, e.Index)
		if bad(x) || bad(i) {
			return &Type{Kind: KInvalid}
		}
		if x.Kind == KAny {
			return &Type{Kind: KAny}
		}
		if x.Kind != KSlice || !(i.Kind == KInt || i.Kind == KAny) {
			return k.errAt(c, e, "OUI0032", "cannot index %s with %s", x, i)
		}
		return x.Elem
	case *ast.UnaryExpr:
		t := k.typeOf(c, e.X)
		if bad(t) {
			return t
		}
		switch e.Op {
		case token.NOT:
			if t.Kind != KBool && t.Kind != KAny {
				return k.errAt(c, e, "OUI0032", "! needs a bool, not %s", t)
			}
			return &Type{Kind: KBool, Untyped: t.Untyped}
		case token.SUB, token.ADD:
			if !t.numeric() && t.Kind != KAny {
				return k.errAt(c, e, "OUI0032", "unary %s needs a number, not %s", e.Op, t)
			}
			return t
		}
		return k.errAt(c, e, "OUI0030", "operator %s is not supported in a binding", e.Op)
	case *ast.BinaryExpr:
		return k.binary(c, e)
	case *ast.CallExpr:
		return k.call(c, e)
	case *ast.FuncLit:
		return k.errAt(c, e, "OUI0032", "a function is only valid as a component callback parameter")
	}
	return k.errAt(c, e, "OUI0030", "this kind of expression is not supported in a binding")
}

func (k *checker) ident(c *exprCtx, id *ast.Ident) *Type {
	name := id.Name
	if name == "_" {
		return k.errAt(c, id, "OUI0031", "unknown name _")
	}
	if t, kind, ok := k.sc.find(name); ok {
		c.uses[id] = kind
		if kind == UseRow {
			c.rows[name] = true
		}
		return t
	}
	if c.event && name == "e" {
		c.uses[id] = UseEvent
		if c.evType != nil {
			return c.evType
		}
		return &Type{Kind: KAny}
	}
	if f := k.comp.field(name); f != nil {
		c.uses[id] = UseField
		if f.Role == RoleState || f.Role == RoleParam {
			c.deps |= 1 << uint(f.Index)
		} else {
			c.other = true
		}
		return f.Type
	}
	if m, ok := k.comp.Methods[name]; ok {
		c.other = true
		if len(m.Params) == 0 && m.Results == 1 && m.Result != nil && m.Result.Kind != KInvalid {
			// a computed member: a method with no parameters and one result reads like a field
			c.uses[id] = UseComputed
			return m.Result
		}
		c.uses[id] = UseMethod
		return k.errAt(c, id, "OUI0032", "%s is a method; call it, or give it no parameters and one result to read it as a value", name)
	}
	if t, ok := k.comp.Pkg.Consts[name]; ok {
		c.uses[id] = UseConst
		return t
	}
	switch name {
	case "true", "false":
		return &Type{Kind: KBool, Untyped: true}
	case "nil":
		// For comparing a pointer or a callback with nil; it matches any type.
		return &Type{Kind: KAny, Untyped: true}
	}
	return k.errAt(c, id, "OUI0031", "%s is not a field, method, row variable or constant of %s; declare it on the struct or fix the name", name, k.comp.Name)
}

func (k *checker) selector(c *exprCtx, s *ast.SelectorExpr) *Type {
	x := k.typeOf(c, s.X)
	if bad(x) {
		return x
	}
	switch x.Kind {
	case KAny:
		return &Type{Kind: KAny}
	case KRecord:
		if t, ok := x.Rec.Fields[s.Sel.Name]; ok {
			return t
		}
	}
	k.diag("OUI0031", k.offOf(c, s.Sel.Pos()), "%s has no field %s", x, s.Sel.Name)
	return &Type{Kind: KInvalid}
}

func (k *checker) binary(c *exprCtx, e *ast.BinaryExpr) *Type {
	l := k.typeOf(c, e.X)
	r := k.typeOf(c, e.Y)
	if bad(l) || bad(r) {
		return &Type{Kind: KInvalid}
	}
	untyped := l.Untyped && r.Untyped
	switch e.Op {
	case token.LAND, token.LOR:
		if (l.Kind != KBool && l.Kind != KAny) || (r.Kind != KBool && r.Kind != KAny) {
			return k.errAt(c, e, "OUI0032", "%s needs bool operands, not %s and %s", e.Op, l, r)
		}
		return &Type{Kind: KBool, Untyped: untyped}
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		if !comparable2(l, r) {
			return k.errAt(c, e, "OUI0032", "cannot compare %s with %s", l, r)
		}
		return &Type{Kind: KBool, Untyped: untyped}
	case token.ADD, token.SUB, token.MUL, token.QUO, token.REM:
		if l.Kind == KAny || r.Kind == KAny {
			if l.Kind == KAny {
				return r
			}
			return l
		}
		if l.Kind == KString && r.Kind == KString && e.Op == token.ADD {
			return &Type{Kind: KString, Untyped: untyped}
		}
		if l.numeric() && r.numeric() {
			switch {
			case l.Untyped && r.Untyped:
				if l.Kind == KFloat64 || r.Kind == KFloat64 {
					return &Type{Kind: KFloat64, Untyped: true}
				}
				return l
			case l.Untyped:
				return r
			case r.Untyped:
				return l
			case l.Kind == r.Kind:
				return l
			}
		}
		return k.errAt(c, e, "OUI0032", "operator %s does not apply to %s and %s", e.Op, l, r)
	}
	return k.errAt(c, e, "OUI0030", "operator %s is not supported in a binding", e.Op)
}

func comparable2(l, r *Type) bool {
	if l.Kind == KAny || r.Kind == KAny {
		return true
	}
	if l.numeric() && r.numeric() {
		return l.Untyped || r.Untyped || l.Kind == r.Kind
	}
	return l.Kind == r.Kind && (l.Kind == KString || l.Kind == KBool)
}

func (k *checker) call(c *exprCtx, e *ast.CallExpr) *Type {
	switch f := e.Fun.(type) {
	case *ast.Ident:
		if _, _, shadow := k.sc.find(f.Name); !shadow && k.comp.field(f.Name) == nil {
			if f.Name == "len" {
				if len(e.Args) != 1 {
					return k.errAt(c, e, "OUI0032", "len takes one argument")
				}
				t := k.typeOf(c, e.Args[0])
				if bad(t) {
					return t
				}
				if t.Kind != KSlice && t.Kind != KString && t.Kind != KAny {
					return k.errAt(c, e.Args[0], "OUI0032", "len needs a list or string, not %s", t)
				}
				return &Type{Kind: KInt}
			}
			if kind, ok := builtinConv[f.Name]; ok && k.comp.Methods[f.Name] == nil {
				if len(e.Args) != 1 {
					return k.errAt(c, e, "OUI0032", "%s takes one argument", f.Name)
				}
				t := k.typeOf(c, e.Args[0])
				if bad(t) {
					return t
				}
				return &Type{Kind: kind}
			}
			if m, ok := k.comp.Methods[f.Name]; ok {
				c.uses[f] = UseMethod
				c.other = true
				return k.callMethod(c, e, f.Name, m)
			}
			if m := k.generatedMethod(f.Name); m != nil {
				c.uses[f] = UseMethod
				c.other = true
				return k.callMethod(c, e, f.Name, m)
			}
		}
		return k.errAt(c, f, "OUI0031", "%s is not a function a binding can call", f.Name)
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok {
			if _, _, shadow := k.sc.find(x.Name); !shadow && k.comp.field(x.Name) == nil {
				name := x.Name + "." + f.Sel.Name
				if kind, ok := pkgFuncs[name]; ok {
					c.imps[x.Name] = true
					for _, a := range e.Args {
						if bad(k.typeOf(c, a)) {
							return &Type{Kind: KInvalid}
						}
					}
					return &Type{Kind: kind}
				}
				if _, isPkg := stdPackages[x.Name]; isPkg {
					return k.errAt(c, f.Sel, "OUI0031", "%s is not available in a binding; call it from a method", name)
				}
			}
		}
		// a method call on a value, e.g. Items.Len(): only through a field's methods, which the checker does not know
		x := k.typeOf(c, f.X)
		if bad(x) {
			return x
		}
		if x.Kind == KRecord && ast.IsExported(f.Sel.Name) {
			if m, ok := x.Rec.Methods[f.Sel.Name]; ok {
				return k.callMethod(c, e, x.Name+"."+f.Sel.Name, m)
			}
		}
		if x.Kind == KAny {
			for _, a := range e.Args {
				k.typeOf(c, a)
			}
			return &Type{Kind: KAny}
		}
		return k.errAt(c, f.Sel, "OUI0031", "%s has no method %s", x, f.Sel.Name)
	}
	return k.errAt(c, e, "OUI0030", "this call is not supported in a binding")
}

// generatedMethod models the methods the generator writes for the component's state: SetX(v) for
// a state or param field X, and NotifyXChanged() for the same, so a template callback can call them
// as it calls a method written by hand. A hand-written method of the same name has been looked up
// first (and the generator refuses it for a setter: OUI0005).
func (k *checker) generatedMethod(name string) *Method {
	var field string
	notify := false
	switch {
	case strings.HasPrefix(name, "Set") && len(name) > len("Set"):
		field = name[len("Set"):]
	case strings.HasPrefix(name, "Notify") && strings.HasSuffix(name, "Changed") && len(name) > len("NotifyChanged"):
		field, notify = name[len("Notify"):len(name)-len("Changed")], true
	default:
		return nil
	}
	f := k.comp.field(field)
	if f == nil || (f.Role != RoleState && f.Role != RoleParam) || !f.Exported || bad(f.Type) {
		return nil
	}
	if notify {
		return &Method{Name: name}
	}
	return &Method{Name: name, Params: []*MethodParam{{Name: "v", Type: f.Type}}}
}

var stdPackages = map[string]bool{"strings": true, "strconv": true, "fmt": true, "math": true}

// assignable reports whether a value of type src can be used where dst is expected.
func assignable(dst, src *Type) bool {
	if dst == nil || src == nil || dst.Kind == KInvalid || src.Kind == KInvalid || dst.Kind == KAny || src.Kind == KAny {
		return true
	}
	if src.Untyped {
		switch {
		case dst.numeric():
			return src.numeric() && (src.Kind != KFloat64 || dst.Kind == KFloat64 || dst.Kind == KFloat32)
		case dst.Kind == src.Kind:
			return true
		}
		return false
	}
	if dst.Kind != src.Kind {
		return false
	}
	// A named type (type Variant string) takes only its own values or an untyped constant.
	if (dst.Pkg != nil || src.Pkg != nil) && dst.Kind != KFunc && dst.GoSource != src.GoSource {
		return false
	}
	switch dst.Kind {
	case KSlice:
		return assignable(dst.Elem, src.Elem) && dst.Elem.Kind == src.Elem.Kind
	case KRecord:
		return dst.Name == src.Name && dst.Ptr == src.Ptr && dst.Pkg == src.Pkg
	}
	return true
}

// ---- statements -------------------------------------------------------------------------------

const stmtPrefix = "package p\nfunc _() {\n"

// parseStmts parses {statements} for a handler.
func (k *checker) parseStmts(te *template.Expr) *Stmts { return k.parseStmtsFor(te, true, nil) }

// parseStmtsFor parses {statements}; event says whether `e` names the event, and evType gives it a
// type (a typed proxy event's argument).
func (k *checker) parseStmtsFor(te *template.Expr, event bool, evType *Type) *Stmts {
	c := &exprCtx{fset: token.NewFileSet(), base: te.Start.Offset - len(stmtPrefix), uses: map[*ast.Ident]Use{}, rows: map[string]bool{},
		imps: map[string]bool{}, event: event, evType: evType, writes: map[ast.Stmt]*Write{}}
	f, err := parser.ParseFile(c.fset, "", stmtPrefix+te.Src+"\n}", parser.SkipObjectResolution)
	if err != nil {
		k.syntaxError(te, err, len(stmtPrefix))
		return nil
	}
	body := f.Decls[0].(*ast.FuncDecl).Body
	st := k.stmts(c, te.Src, body.List)
	st.Pos = te.Start
	return st
}

func (k *checker) stmts(c *exprCtx, src string, list []ast.Stmt) *Stmts {
	s := &Stmts{Fset: c.fset, Src: src, List: list, Uses: c.uses, Writes: c.writes, Imports: c.imps, Rows: c.rows}
	for _, st := range list {
		k.stmt(c, st)
	}
	return s
}

func (k *checker) stmt(c *exprCtx, st ast.Stmt) {
	switch st := st.(type) {
	case *ast.ExprStmt:
		if _, ok := st.X.(*ast.CallExpr); !ok {
			k.diag("OUI0030", k.offOf(c, st.Pos()), "only a call can be used as a statement")
			return
		}
		k.typeOf(c, st.X)
	case *ast.IncDecStmt:
		t, w := k.target(c, st.X)
		if t != nil && !t.numeric() && t.Kind != KAny {
			k.diag("OUI0032", k.offOf(c, st.Pos()), "%s needs a number, not %s", st.Tok, t)
		}
		if w != nil {
			c.writes[st] = w
		}
	case *ast.AssignStmt:
		if len(st.Lhs) != 1 || len(st.Rhs) != 1 || st.Tok == token.DEFINE {
			k.diag("OUI0030", k.offOf(c, st.Pos()), "a handler assigns one existing member with = or an operator such as +=")
			return
		}
		lt, w := k.target(c, st.Lhs[0])
		rt := k.typeOf(c, st.Rhs[0])
		if lt == nil || bad(rt) {
			return
		}
		if st.Tok == token.ASSIGN && !assignable(lt, rt) {
			k.diag("OUI0032", k.offOf(c, st.Rhs[0].Pos()), "cannot assign %s to %s", rt, lt)
		}
		if st.Tok != token.ASSIGN && !(lt.numeric() && (rt.numeric() || rt.Kind == KAny) || lt.Kind == KString && st.Tok == token.ADD_ASSIGN || lt.Kind == KAny) {
			k.diag("OUI0032", k.offOf(c, st.Pos()), "%s does not apply to %s and %s", st.Tok, lt, rt)
		}
		if w != nil {
			c.writes[st] = w
		}
	case *ast.IfStmt:
		if st.Init != nil {
			k.diag("OUI0030", k.offOf(c, st.Init.Pos()), "an if in a handler has no init statement")
		}
		if t := k.typeOf(c, st.Cond); !bad(t) && t.Kind != KBool && t.Kind != KAny {
			k.diag("OUI0032", k.offOf(c, st.Cond.Pos()), "the condition must be a bool, not %s", t)
		}
		for _, b := range st.Body.List {
			k.stmt(c, b)
		}
		if st.Else != nil {
			k.stmt(c, st.Else)
		}
	case *ast.BlockStmt:
		for _, b := range st.List {
			k.stmt(c, b)
		}
	default:
		k.diag("OUI0030", k.offOf(c, st.Pos()), "this statement is not supported in a handler written in a template; call a method")
	}
}

// target types an assignment target. A state field is assigned through its setter; an element of a
// list held in state is changed in place and the field notified. The write is nil for anything else
// that is allowed (a field of a row variable).
func (k *checker) target(c *exprCtx, e ast.Expr) (*Type, *Write) {
	root := e
	mutates := false
	for {
		switch x := root.(type) {
		case *ast.IndexExpr:
			root, mutates = x.X, true
			continue
		case *ast.SelectorExpr:
			root, mutates = x.X, true
			continue
		case *ast.ParenExpr:
			root = x.X
			continue
		}
		break
	}
	id, ok := root.(*ast.Ident)
	if !ok {
		k.diag("OUI0041", k.offOf(c, e.Pos()), "cannot assign to this expression")
		return nil, nil
	}
	t := k.typeOf(c, e)
	if bad(t) {
		return nil, nil
	}
	if _, _, isRow := k.sc.find(id.Name); isRow {
		return t, nil
	}
	f := k.comp.field(id.Name)
	if f == nil || (f.Role != RoleState && f.Role != RoleParam) {
		k.diag("OUI0041", k.offOf(c, e.Pos()), "%s is not a state or param field; declare it with `oneui:\"state\"`", id.Name)
		return nil, nil
	}
	return t, &Write{Field: f, Mutates: mutates}
}

// callMethod checks a call of method m (of the component or of a row's struct) and returns its result type.
func (k *checker) callMethod(c *exprCtx, e *ast.CallExpr, name string, m *Method) *Type {
	if len(e.Args) != len(m.Params) {
		return k.errAt(c, e, "OUI0032", "%s takes %d arguments, not %d", name, len(m.Params), len(e.Args))
	}
	for i, a := range e.Args {
		t := k.typeOf(c, a)
		if bad(t) {
			return t
		}
		if pt := m.Params[i].Type; pt != nil && pt.Kind != KInvalid && !assignable(pt, t) {
			return k.errAt(c, a, "OUI0032", "cannot pass %s as %s to %s", t, pt, name)
		}
	}
	switch {
	case m.Results == 0:
		return &Type{Kind: KVoid}
	case m.Result != nil && m.Result.Kind != KInvalid:
		return m.Result
	}
	return &Type{Kind: KAny}
}

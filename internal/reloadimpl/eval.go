package reloadimpl

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/compiler"
	"recursiveai.org/go/oneui/rt"
)

// env is what an expression or statement list reads: the component, the variables of the enclosing
// each blocks, the event of a handler and the names a callback declares.
type env struct {
	in     *instance
	rows   []*rowVar
	ev     *oneui.Event
	evv    reflect.Value // the argument of a typed proxy's event, when it has one
	locals map[string]reflect.Value
}

type rowVar struct {
	name string
	get  func() reflect.Value
	set  func(reflect.Value)
}

func (e *env) with(rv ...*rowVar) *env {
	n := *e
	n.rows = append(append([]*rowVar(nil), e.rows...), rv...)
	return &n
}

func (e *env) row(name string) *rowVar {
	for i := len(e.rows) - 1; i >= 0; i-- {
		if e.rows[i].name == name {
			return e.rows[i]
		}
	}
	return nil
}

// evalError is a failure while interpreting; it is raised as a panic inside the interpreter and
// recovered at its entry points, which report it to the context.
type evalError struct{ err error }

func fail(format string, a ...any) { panic(evalError{fmt.Errorf("reload: "+format, a...)}) }

// guard runs fn and reports an interpreter failure to the context instead of letting it escape.
func (in *instance) guard(fn func()) {
	defer func() {
		if p := recover(); p != nil {
			if ee, ok := p.(evalError); ok {
				in.ctx.Report(ee.err)
				return
			}
			panic(p)
		}
	}()
	fn()
}

// ---- expressions ---------------------------------------------------------------------------

func (e *env) expr(x *compiler.Expr) reflect.Value { return e.eval(x.Node, x.Uses) }

func (e *env) str(x *compiler.Expr) string { return format(e.expr(x)) }

func (e *env) boolean(x *compiler.Expr) bool { return truth(e.expr(x)) }

func format(v reflect.Value) string {
	if !v.IsValid() {
		return ""
	}
	return rt.Format(v.Interface())
}

func truth(v reflect.Value) bool {
	v = deref(v)
	return v.IsValid() && v.Kind() == reflect.Bool && v.Bool()
}

func deref(v reflect.Value) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}

func isLit(n ast.Expr) bool {
	switch x := n.(type) {
	case *ast.BasicLit:
		return true
	case *ast.ParenExpr:
		return isLit(x.X)
	case *ast.UnaryExpr:
		return isLit(x.X)
	}
	return false
}

func (e *env) eval(n ast.Expr, uses map[*ast.Ident]compiler.Use) reflect.Value {
	switch x := n.(type) {
	case *ast.ParenExpr:
		return e.eval(x.X, uses)
	case *ast.BasicLit:
		switch x.Kind {
		case token.INT:
			v, err := strconv.ParseInt(x.Value, 0, 64)
			if err != nil {
				fail("bad number %s", x.Value)
			}
			return reflect.ValueOf(int(v))
		case token.FLOAT:
			v, err := strconv.ParseFloat(x.Value, 64)
			if err != nil {
				fail("bad number %s", x.Value)
			}
			return reflect.ValueOf(v)
		case token.STRING, token.CHAR:
			if x.Kind == token.CHAR {
				r, _, _, err := strconv.UnquoteChar(x.Value[1:len(x.Value)-1], '\'')
				if err != nil {
					fail("bad character %s", x.Value)
				}
				return reflect.ValueOf(r)
			}
			s, err := strconv.Unquote(x.Value)
			if err != nil {
				fail("bad string %s", x.Value)
			}
			return reflect.ValueOf(s)
		}
	case *ast.Ident:
		return e.ident(x, uses)
	case *ast.UnaryExpr:
		v := deref(e.eval(x.X, uses))
		switch x.Op {
		case token.NOT:
			return reflect.ValueOf(!truth(v))
		case token.SUB:
			switch v.Kind() {
			case reflect.Float32, reflect.Float64:
				return reflect.ValueOf(-v.Float()).Convert(v.Type())
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				return reflect.ValueOf(-v.Int()).Convert(v.Type())
			}
		case token.ADD:
			return v
		}
	case *ast.BinaryExpr:
		return e.binary(x, uses)
	case *ast.SelectorExpr:
		base := deref(e.eval(x.X, uses))
		if !base.IsValid() {
			fail("%s of nothing", x.Sel.Name)
		}
		if base.Kind() == reflect.Struct {
			if f := base.FieldByName(x.Sel.Name); f.IsValid() {
				return f
			}
		}
		if m := methodOf(e.eval(x.X, uses), x.Sel.Name); m.IsValid() {
			return callValue(m, nil)
		}
		fail("no field or method %s", x.Sel.Name)
	case *ast.IndexExpr:
		base := deref(e.eval(x.X, uses))
		idx := deref(e.eval(x.Index, uses))
		switch base.Kind() {
		case reflect.Slice, reflect.Array, reflect.String:
			i := int(toInt(idx))
			if i < 0 || i >= base.Len() {
				fail("index %d out of range", i)
			}
			if base.Kind() == reflect.String {
				return reflect.ValueOf(base.String()[i])
			}
			return base.Index(i)
		case reflect.Map:
			v := base.MapIndex(idx)
			if !v.IsValid() {
				return reflect.Zero(base.Type().Elem())
			}
			return v
		}
	case *ast.CallExpr:
		return e.call(x, uses)
	case *ast.FuncLit:
		fail("a function literal is only allowed as a callback parameter")
	}
	fail("cannot evaluate %T", n)
	return reflect.Value{}
}

func (e *env) ident(x *ast.Ident, uses map[*ast.Ident]compiler.Use) reflect.Value {
	if u, ok := uses[x]; ok {
		switch u {
		case compiler.UseField:
			f := e.in.rv.Elem().FieldByName(x.Name)
			if !f.IsValid() {
				fail("no field %s", x.Name)
			}
			return f
		case compiler.UseComputed:
			return callValue(methodOf(e.in.rv, x.Name), nil)
		case compiler.UseMethod:
			return methodOf(e.in.rv, x.Name)
		case compiler.UseRow:
			if r := e.row(x.Name); r != nil {
				return r.get()
			}
		case compiler.UseConst:
			if v, ok := e.in.def.pkg.Consts[x.Name]; ok {
				return reflect.ValueOf(v)
			}
			fail("constant %s is not known to the reload tables", x.Name)
		case compiler.UseEvent:
			if e.evv.IsValid() {
				return e.evv
			}
			return reflect.ValueOf(e.ev)
		case compiler.UseLocal:
			if v, ok := e.locals[x.Name]; ok {
				return v
			}
		}
		fail("cannot resolve %s", x.Name)
	}
	switch x.Name {
	case "true":
		return reflect.ValueOf(true)
	case "false":
		return reflect.ValueOf(false)
	case "nil":
		return reflect.Value{}
	}
	if v, ok := e.locals[x.Name]; ok {
		return v
	}
	if r := e.row(x.Name); r != nil {
		return r.get()
	}
	fail("cannot resolve %s", x.Name)
	return reflect.Value{}
}

func methodOf(v reflect.Value, name string) reflect.Value {
	if !v.IsValid() {
		return reflect.Value{}
	}
	if v.Kind() != reflect.Pointer && v.CanAddr() {
		v = v.Addr()
	}
	if m := v.MethodByName(name); m.IsValid() {
		return m
	}
	return hiddenMethod(v, name)
}

func callValue(m reflect.Value, args []reflect.Value) reflect.Value {
	if !m.IsValid() {
		fail("no such method")
	}
	t := m.Type()
	if t.NumIn() != len(args) && !t.IsVariadic() {
		fail("method takes %d arguments, got %d", t.NumIn(), len(args))
	}
	for i := range args {
		if i < t.NumIn() {
			args[i] = conv(args[i], t.In(i))
		}
	}
	out := m.Call(args)
	if len(out) == 0 {
		return reflect.Value{}
	}
	return out[0]
}

func (e *env) call(x *ast.CallExpr, uses map[*ast.Ident]compiler.Use) reflect.Value {
	args := func() []reflect.Value {
		out := make([]reflect.Value, len(x.Args))
		for i, a := range x.Args {
			out[i] = e.eval(a, uses)
		}
		return out
	}
	switch f := x.Fun.(type) {
	case *ast.Ident:
		if _, isUse := uses[f]; !isUse {
			a := args()
			switch f.Name {
			case "len":
				return reflect.ValueOf(deref(a[0]).Len())
			case "int", "int64", "float32", "float64", "string", "bool":
				t := map[string]reflect.Type{"int": reflect.TypeOf(0), "int64": reflect.TypeOf(int64(0)),
					"float32": reflect.TypeOf(float32(0)), "float64": reflect.TypeOf(0.0),
					"string": reflect.TypeOf(""), "bool": reflect.TypeOf(false)}[f.Name]
				return conv(a[0], t)
			}
		}
		if u, ok := uses[f]; ok && (u == compiler.UseMethod || u == compiler.UseComputed) {
			return callValue(methodOf(e.in.rv, f.Name), args())
		}
		if v, ok := e.locals[f.Name]; ok && v.Kind() == reflect.Func {
			return callValue(v, args())
		}
	case *ast.SelectorExpr:
		return callValue(methodOf(e.eval(f.X, uses), f.Sel.Name), args())
	}
	fail("cannot call this expression")
	return reflect.Value{}
}

func isInt(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return true
	}
	return false
}

func isFloat(k reflect.Kind) bool { return k == reflect.Float32 || k == reflect.Float64 }

func toInt(v reflect.Value) int64 {
	v = deref(v)
	switch {
	case isInt(v.Kind()):
		return v.Int()
	case isFloat(v.Kind()):
		return int64(v.Float())
	case v.Kind() >= reflect.Uint && v.Kind() <= reflect.Uint64:
		return int64(v.Uint())
	}
	fail("not a number")
	return 0
}

func toFloat(v reflect.Value) float64 {
	v = deref(v)
	if isFloat(v.Kind()) {
		return v.Float()
	}
	return float64(toInt(v))
}

func (e *env) binary(x *ast.BinaryExpr, uses map[*ast.Ident]compiler.Use) reflect.Value {
	if x.Op == token.LAND || x.Op == token.LOR {
		l := truth(e.eval(x.X, uses))
		if x.Op == token.LAND && !l {
			return reflect.ValueOf(false)
		}
		if x.Op == token.LOR && l {
			return reflect.ValueOf(true)
		}
		return reflect.ValueOf(truth(e.eval(x.Y, uses)))
	}
	l, r := deref(e.eval(x.X, uses)), deref(e.eval(x.Y, uses))
	ll, rl := isLit(x.X), isLit(x.Y)
	switch x.Op {
	case token.EQL, token.NEQ:
		eq := equal(l, r)
		return reflect.ValueOf(eq == (x.Op == token.EQL))
	}
	if l.Kind() == reflect.String && r.Kind() == reflect.String {
		switch x.Op {
		case token.ADD:
			return reflect.ValueOf(l.String() + r.String()).Convert(l.Type())
		case token.LSS:
			return reflect.ValueOf(l.String() < r.String())
		case token.LEQ:
			return reflect.ValueOf(l.String() <= r.String())
		case token.GTR:
			return reflect.ValueOf(l.String() > r.String())
		case token.GEQ:
			return reflect.ValueOf(l.String() >= r.String())
		}
	}
	if !(l.IsValid() && r.IsValid()) {
		fail("operands of %s are not values", x.Op)
	}
	// Untyped constants take the type of the other operand; typed numbers of different kinds were
	// ruled out by the checker.
	lt := l.Type()
	if isFloat(l.Kind()) || isFloat(r.Kind()) {
		a, b := toFloat(l), toFloat(r)
		var res float64
		switch x.Op {
		case token.ADD:
			res = a + b
		case token.SUB:
			res = a - b
		case token.MUL:
			res = a * b
		case token.QUO:
			res = a / b
		case token.LSS:
			return reflect.ValueOf(a < b)
		case token.LEQ:
			return reflect.ValueOf(a <= b)
		case token.GTR:
			return reflect.ValueOf(a > b)
		case token.GEQ:
			return reflect.ValueOf(a >= b)
		default:
			fail("operator %s on numbers", x.Op)
		}
		t := lt
		if ll && !rl || !isFloat(l.Kind()) && !ll {
			t = r.Type()
		}
		if !isFloat(t.Kind()) {
			t = reflect.TypeOf(0.0)
		}
		return reflect.ValueOf(res).Convert(t)
	}
	a, b := toInt(l), toInt(r)
	var res int64
	switch x.Op {
	case token.ADD:
		res = a + b
	case token.SUB:
		res = a - b
	case token.MUL:
		res = a * b
	case token.QUO:
		if b == 0 {
			fail("division by zero")
		}
		res = a / b
	case token.REM:
		if b == 0 {
			fail("division by zero")
		}
		res = a % b
	case token.LSS:
		return reflect.ValueOf(a < b)
	case token.LEQ:
		return reflect.ValueOf(a <= b)
	case token.GTR:
		return reflect.ValueOf(a > b)
	case token.GEQ:
		return reflect.ValueOf(a >= b)
	default:
		fail("operator %s on numbers", x.Op)
	}
	t := lt
	if ll && !rl {
		t = r.Type()
	}
	return reflect.ValueOf(res).Convert(t)
}

func equal(l, r reflect.Value) bool {
	if !l.IsValid() || !r.IsValid() {
		return !l.IsValid() && !r.IsValid()
	}
	if (isInt(l.Kind()) || isFloat(l.Kind())) && (isInt(r.Kind()) || isFloat(r.Kind())) {
		if isFloat(l.Kind()) || isFloat(r.Kind()) {
			return toFloat(l) == toFloat(r)
		}
		return toInt(l) == toInt(r)
	}
	if l.Type() != r.Type() {
		return false
	}
	return l.Comparable() && l.Equal(r)
}

// conv converts v to type t where Go would accept the value there.
func conv(v reflect.Value, t reflect.Type) reflect.Value {
	if !v.IsValid() {
		return reflect.Zero(t)
	}
	if v.Type().AssignableTo(t) {
		return v
	}
	if v.Type().ConvertibleTo(t) && t.Kind() != reflect.String || v.Kind() == reflect.String && t.Kind() == reflect.String {
		return v.Convert(t)
	}
	fail("cannot use a %s as %s", v.Type(), t)
	return reflect.Value{}
}

// ---- statements ----------------------------------------------------------------------------

func (e *env) run(s *compiler.Stmts) {
	for _, st := range s.List {
		e.stmt(s, st)
	}
}

func (e *env) stmt(s *compiler.Stmts, st ast.Stmt) {
	switch st := st.(type) {
	case *ast.ExprStmt:
		e.eval(st.X, s.Uses)
	case *ast.IncDecStmt:
		cur := e.eval(st.X, s.Uses)
		one := reflect.ValueOf(1)
		op := token.ADD
		if st.Tok == token.DEC {
			op = token.SUB
		}
		e.assign(s, st, st.X, arith(cur, one, op))
	case *ast.AssignStmt:
		rhs := e.eval(st.Rhs[0], s.Uses)
		switch st.Tok {
		case token.ASSIGN:
			e.assign(s, st, st.Lhs[0], rhs)
		case token.DEFINE:
			if id, ok := st.Lhs[0].(*ast.Ident); ok {
				if e.locals == nil {
					e.locals = map[string]reflect.Value{}
				}
				v := reflect.New(rhs.Type()).Elem()
				v.Set(rhs)
				e.locals[id.Name] = v
			}
		default:
			op := map[token.Token]token.Token{token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB,
				token.MUL_ASSIGN: token.MUL, token.QUO_ASSIGN: token.QUO, token.REM_ASSIGN: token.REM}[st.Tok]
			if op == token.ILLEGAL {
				fail("unsupported assignment %s", st.Tok)
			}
			e.assign(s, st, st.Lhs[0], arith(e.eval(st.Lhs[0], s.Uses), rhs, op))
		}
	case *ast.IfStmt:
		if truth(e.eval(st.Cond, s.Uses)) {
			for _, b := range st.Body.List {
				e.stmt(s, b)
			}
		} else if st.Else != nil {
			e.stmt(s, st.Else)
		}
	case *ast.BlockStmt:
		for _, b := range st.List {
			e.stmt(s, b)
		}
	default:
		fail("unsupported statement %T", st)
	}
}

// arith applies a binary operator to two evaluated numbers or strings.
func arith(l, r reflect.Value, op token.Token) reflect.Value {
	l, r = deref(l), deref(r)
	if l.Kind() == reflect.String {
		return reflect.ValueOf(l.String() + r.String()).Convert(l.Type())
	}
	if isFloat(l.Kind()) || isFloat(r.Kind()) {
		a, b := toFloat(l), toFloat(r)
		var res float64
		switch op {
		case token.ADD:
			res = a + b
		case token.SUB:
			res = a - b
		case token.MUL:
			res = a * b
		case token.QUO:
			res = a / b
		}
		return reflect.ValueOf(res).Convert(l.Type())
	}
	a, b := toInt(l), toInt(r)
	var res int64
	switch op {
	case token.ADD:
		res = a + b
	case token.SUB:
		res = a - b
	case token.MUL:
		res = a * b
	case token.QUO:
		if b == 0 {
			fail("division by zero")
		}
		res = a / b
	case token.REM:
		if b == 0 {
			fail("division by zero")
		}
		res = a % b
	}
	return reflect.ValueOf(res).Convert(l.Type())
}

// assign stores v into the target of an assignment. A write to state goes through the generated
// setter, so the nodes bound to it update; a write into part of a value (a list element, a field
// of a row) is made in place and the list is told it changed.
func (e *env) assign(s *compiler.Stmts, st ast.Stmt, lhs ast.Expr, v reflect.Value) {
	w := s.Writes[st]
	if id, ok := lhs.(*ast.Ident); ok {
		switch s.Uses[id] {
		case compiler.UseField:
			if w != nil && !w.Mutates {
				e.setState(id.Name, v)
				return
			}
			f := e.in.rv.Elem().FieldByName(id.Name)
			f.Set(conv(v, f.Type()))
			return
		case compiler.UseRow:
			if r := e.row(id.Name); r != nil && r.set != nil {
				r.set(v)
				return
			}
		case compiler.UseLocal:
			if loc, ok := e.locals[id.Name]; ok {
				loc.Set(conv(v, loc.Type()))
				return
			}
		}
		fail("cannot assign to %s", id.Name)
	}
	e.assignPart(s, lhs, v)
	if w != nil && w.Field != nil {
		e.notify(w.Field.Name)
	}
}

// assignPart assigns to an element or a field. Row items are stored as values, so the row variable
// is rewritten with the changed copy.
func (e *env) assignPart(s *compiler.Stmts, lhs ast.Expr, v reflect.Value) {
	switch x := lhs.(type) {
	case *ast.IndexExpr:
		base := deref(e.eval(x.X, s.Uses))
		i := int(toInt(e.eval(x.Index, s.Uses)))
		if base.Kind() != reflect.Slice || i < 0 || i >= base.Len() {
			fail("cannot assign to this element")
		}
		el := base.Index(i)
		el.Set(conv(v, el.Type()))
	case *ast.SelectorExpr:
		root := x.X
		if id, ok := root.(*ast.Ident); ok && s.Uses[id] == compiler.UseRow {
			r := e.row(id.Name)
			cur := deref(r.get())
			cp := reflect.New(cur.Type()).Elem()
			cp.Set(cur)
			f := cp.FieldByName(x.Sel.Name)
			if !f.IsValid() {
				fail("no field %s", x.Sel.Name)
			}
			f.Set(conv(v, f.Type()))
			if r.set != nil {
				r.set(cp)
			}
			return
		}
		base := deref(e.eval(x.X, s.Uses))
		if base.Kind() != reflect.Struct || !base.CanSet() {
			fail("cannot assign to field %s", x.Sel.Name)
		}
		f := base.FieldByName(x.Sel.Name)
		f.Set(conv(v, f.Type()))
	default:
		fail("cannot assign to this expression")
	}
}

func (e *env) setState(name string, v reflect.Value) {
	m := e.in.rv.MethodByName("Set" + name)
	if !m.IsValid() {
		fail("no setter Set%s", name)
	}
	callValue(m, []reflect.Value{v})
}

func (e *env) notify(name string) {
	if m := e.in.rv.MethodByName("Notify" + name + "Changed"); m.IsValid() {
		m.Call(nil)
	}
}

// ---- values from text -----------------------------------------------------------------------

// literal evaluates the converted text of a literal parameter.
func literalValue(src string) reflect.Value {
	n, err := parser.ParseExpr(src)
	if err != nil {
		fail("bad literal %q", src)
	}
	e := &env{}
	return e.eval(n, nil)
}

var errNoComponent = errors.New("reload: component is not registered")

func lookupFactory(path, name string) (func() oneui.Component, error) {
	p, ok := packages[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s", errNoComponent, path)
	}
	f, ok := p.Components[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s.%s", errNoComponent, path, name)
	}
	return f, nil
}

func fieldsOf(rv reflect.Value) []string {
	var out []string
	t := rv.Elem().Type()
	for i := 0; i < t.NumField(); i++ {
		if tag := t.Field(i).Tag.Get("oneui"); strings.HasPrefix(tag, "state") || strings.HasPrefix(tag, "param") {
			out = append(out, t.Field(i).Name)
		}
	}
	return out
}

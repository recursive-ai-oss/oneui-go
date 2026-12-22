package compiler

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Kind classifies a Go type the way the template checker sees it.
type Kind int

// The kinds of type a binding can have.
const (
	KInvalid Kind = iota // a type the checker cannot model
	KInt                 // int and the other integer types
	KInt64               // int64 ("long")
	KFloat32             // float32 ("float")
	KFloat64             // float64 ("double")
	KBool
	KString
	KSlice
	KFunc     // func(...): a callback ("action"), with its parameter types in Type.Params
	KRecord   // a named struct declared in the package
	KRef      // oneui.ElementRef, the reference to an element
	KProxyRef // oneui.ProxyRef[P], the reference to an element with a typed proxy; Type.Name is P
	KAny      // the event payload and other values the checker lets through
	KVoid     // a call that returns nothing
)

// Type is a Go type as the checker models it.
type Type struct {
	Kind     Kind
	Elem     *Type   // KSlice
	Name     string  // KRecord: the Go type name
	Rec      *Record // KRecord
	Untyped  bool    // an untyped constant: converts to any type of the same family
	Unsigned bool    // KInt: an unsigned type, or one named over it
	GoSource string  // the type as written in Go, used by the code generator
	Params   []*Type // KFunc: the parameter types of a callback
	Ptr      bool    // KRecord: a pointer to the struct
	// Pkg is the package that declares a named type (a `type Variant string`); nil for predeclared types.
	Pkg *Package
}

// Record is a struct type of the package a template may read fields of.
type Record struct {
	Name   string
	Fields map[string]*Type
	Order  []string
	// Methods are the exported methods a template may call on a value of the type.
	Methods map[string]*Method
}

func (t *Type) numeric() bool {
	return t != nil && (t.Kind == KInt || t.Kind == KInt64 || t.Kind == KFloat32 || t.Kind == KFloat64)
}

// String is the type in Go syntax.
func (t *Type) String() string {
	if t == nil {
		return "invalid"
	}
	if t.GoSource != "" {
		if t.Ptr {
			return "*" + t.GoSource
		}
		return t.GoSource
	}
	switch t.Kind {
	case KInt:
		return "int"
	case KInt64:
		return "int64"
	case KFloat32:
		return "float32"
	case KFloat64:
		return "float64"
	case KBool:
		return "bool"
	case KString:
		return "string"
	case KSlice:
		return "[]" + t.Elem.String()
	case KFunc:
		ps := make([]string, len(t.Params))
		for i, p := range t.Params {
			ps[i] = p.String()
		}
		return "func(" + strings.Join(ps, ", ") + ")"
	case KRecord:
		if t.Ptr {
			return "*" + t.Name
		}
		return t.Name
	case KRef:
		return "oneui.ElementRef"
	case KProxyRef:
		return "oneui.ProxyRef[" + t.Name + "]"
	}
	return "any"
}

// Role says how a struct field takes part in a component.
type Role int

// The roles a field of a component struct can play.
const (
	RolePlain Role = iota // read-only member: re-read after every change
	RoleState             // `oneui:"state"`: changing it updates the nodes bound to it
	RoleParam             // `oneui:"param"`: state a parent sets
	RoleRef               // an ElementRef or ProxyRef bound by ref="{Name}"
)

// Field is a field of a component struct.
type Field struct {
	Name     string
	Type     *Type
	Role     Role
	Required bool
	Index    int // bit index among state and param fields
	Exported bool
}

// Method is a method of a component struct.
type Method struct {
	Name    string
	Params  []*MethodParam
	Results int
	Result  *Type // the type of the single result, when there is one
}

// MethodParam is one parameter of a method.
type MethodParam struct {
	Name     string
	Type     *Type
	TypeName string // the last element of the Go type, e.g. MouseEvent
}

// Component is a component struct found in a package.
type Component struct {
	Name    string
	Pkg     *Package
	Fields  []*Field
	Methods map[string]*Method
	// Slots lists the slot names its template declares; "" is the default slot.
	Slots []string
	// HasTemplate is true when Name.html exists.
	HasTemplate bool
	// Ctor is true when the package has `func NewName() *Name`, which the
	// generated code calls to create child instances so default state applies.
	Ctor bool
	// Hand is a component with no template: it takes any slot name.
	Hand bool
	// ForwardTag and ForwardType are the element the template marks with forward-attrs and its
	// static type attribute; ForwardTag is empty when it marks none.
	ForwardTag, ForwardType string

	body    Block  // the checked template
	scope   string // scope attribute identifier, when the component has a stylesheet
	cssText string // the stylesheet with its selectors scoped
}

// Body is the checked template of the component. It is nil for a component with no template.
func (c *Component) Body() Block { return c.body }

// Scope is the identifier in the data-oui-<id> attribute of the component's elements, and CSS the
// scoped stylesheet text, both empty when the component has no stylesheet.
func (c *Component) Scope() (id, css string) { return c.scope, c.cssText }

func (c *Component) field(name string) *Field {
	for _, f := range c.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// shape is what the loader learned about a top-level type declaration.
type shape struct {
	generic    bool
	isStruct   bool
	embedsComp bool
}

// Package is the model of one Go package that holds components.
type Package struct {
	Dir        string
	Name       string
	ImportPath string
	Comps      map[string]*Component
	Records    map[string]*Record
	Consts     map[string]*Type
	Dups       map[string]bool // type names declared more than once
	Nested     map[string]bool // type names declared inside functions
	Shapes     map[string]shape
	Proxies    map[string]*Proxy   // typed element proxies by tag, declared with //oneui:element
	ProxyErrs  []string            // problems found in proxy declarations
	Enums      map[string][]string // string values of the typed constants of a named string type
	Named      map[string]*Type    // named types whose underlying type is a predeclared one: type Variant string
	Files      []string            // Go file names in order
	methods    map[string]bool
	ctors      map[string]bool    // NewX functions taking nothing and returning *X
	imports    []importSpec       // the imports of the package's files
	deps       []*Package         // loaded packages whose types a field may name as pkg.Type
	foreign    map[string]*Record // structs of dependencies as seen from this package
	typesOnly  bool               // a library used for its types, not its components
}

// importSpec is one import declaration of a package's files.
type importSpec struct{ alias, path string }

// loadPackage parses the Go files of one directory.
//
// deps are packages already loaded whose types the package may name through its imports.
func loadPackage(dir, importPath string, files map[string]string, deps ...*Package) (*Package, error) {
	pkg := &Package{Dir: dir, ImportPath: importPath, Comps: map[string]*Component{}, Records: map[string]*Record{},
		Consts: map[string]*Type{}, Dups: map[string]bool{}, Nested: map[string]bool{}, Shapes: map[string]shape{}, Named: map[string]*Type{},
		Proxies: map[string]*Proxy{}, Enums: map[string][]string{},
		methods: map[string]bool{}, ctors: map[string]bool{}, deps: deps, foreign: map[string]*Record{}}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	fset := token.NewFileSet()
	type structDecl struct {
		spec *ast.TypeSpec
		st   *ast.StructType
	}
	var structs []structDecl
	seen := map[string]int{}
	var asts []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, files[n], parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, goSyntaxError(dir, n, err)
		}
		pkg.Files = append(pkg.Files, n)
		if pkg.Name == "" {
			pkg.Name = f.Name.Name
		}
		asts = append(asts, f)
		for _, im := range f.Imports {
			ip, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				continue
			}
			spec := importSpec{path: ip}
			if im.Name != nil {
				spec.alias = im.Name.Name
			}
			pkg.imports = append(pkg.imports, spec)
		}
	}
	for _, f := range asts {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if id, ok := s.Type.(*ast.Ident); ok && s.TypeParams == nil && !s.Assign.IsValid() {
							if bt := basicType(id.Name); bt != nil {
								nt := *bt
								nt.GoSource, nt.Pkg = s.Name.Name, pkg
								pkg.Named[s.Name.Name] = &nt
							}
						}
						seen[s.Name.Name]++
						if seen[s.Name.Name] > 1 {
							pkg.Dups[s.Name.Name] = true
						}
						sh := shape{generic: s.TypeParams != nil}
						if st, ok := s.Type.(*ast.StructType); ok {
							sh.isStruct = true
							sh.embedsComp = embedsBase(st)
							if s.TypeParams == nil {
								structs = append(structs, structDecl{s, st})
							}
						}
						if _, dup := pkg.Shapes[s.Name.Name]; !dup {
							pkg.Shapes[s.Name.Name] = sh
						}
					case *ast.ValueSpec:
						if d.Tok == token.CONST {
							for i, id := range s.Names {
								pkg.Consts[id.Name] = constType(s, i)
							}
							pkg.noteEnum(s)
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv != nil && len(d.Recv.List) == 1 {
					pkg.methods[recvName(d.Recv.List[0].Type)+"."+d.Name.Name] = true
				}
				if d.Recv == nil && strings.HasPrefix(d.Name.Name, "New") && d.Type.Params.NumFields() == 0 && d.Type.Results.NumFields() == 1 {
					pkg.ctors[d.Name.Name[3:]] = true
				}
				if d.Recv == nil && d.Body != nil {
					ast.Inspect(d.Body, func(n ast.Node) bool {
						if ts, ok := n.(*ast.TypeSpec); ok {
							pkg.Nested[ts.Name.Name] = true
						}
						return true
					})
				}
			}
		}
	}
	// record shells first so field types can refer to each other
	for _, s := range structs {
		if !embedsBase(s.st) {
			pkg.Records[s.spec.Name.Name] = &Record{Name: s.spec.Name.Name, Fields: map[string]*Type{}, Methods: map[string]*Method{}}
		}
	}
	for _, s := range structs {
		if rec, ok := pkg.Records[s.spec.Name.Name]; ok {
			for _, fl := range s.st.Fields.List {
				for _, n := range fl.Names {
					rec.Fields[n.Name] = pkg.typeOf(fl.Type)
					rec.Order = append(rec.Order, n.Name)
				}
			}
		}
	}
	for _, s := range structs {
		if embedsBase(s.st) {
			c := &Component{Name: s.spec.Name.Name, Pkg: pkg, Methods: map[string]*Method{}}
			pkg.fillComponent(c, s.st)
			c.Ctor = pkg.ctors[c.Name]
			pkg.Comps[c.Name] = c
		}
	}
	pkg.loadProxies(asts)
	for _, f := range asts {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
				continue
			}
			rn := recvName(fd.Recv.List[0].Type)
			c, rec := pkg.Comps[rn], pkg.Records[rn]
			if c == nil && rec == nil {
				continue
			}
			m := &Method{Name: fd.Name.Name}
			if fd.Type.Params != nil {
				for _, p := range fd.Type.Params.List {
					tn := typeTail(p.Type)
					add := func(name string) {
						m.Params = append(m.Params, &MethodParam{Name: name, Type: pkg.typeOf(p.Type), TypeName: tn})
					}
					if len(p.Names) == 0 {
						add("")
					}
					for _, n := range p.Names {
						add(n.Name)
					}
				}
			}
			if fd.Type.Results != nil {
				for _, r := range fd.Type.Results.List {
					if len(r.Names) == 0 {
						m.Results++
					} else {
						m.Results += len(r.Names)
					}
				}
				if m.Results == 1 && len(fd.Type.Results.List) == 1 {
					m.Result = pkg.typeOf(fd.Type.Results.List[0].Type)
				}
			}
			if c != nil {
				c.Methods[m.Name] = m
			} else if fd.Name.IsExported() {
				rec.Methods[m.Name] = m
			}
		}
	}
	return pkg, nil
}

func recvName(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if p, ok := e.(*ast.ParenExpr); ok {
		e = p.X
	}
	if ix, ok := e.(*ast.IndexExpr); ok {
		e = ix.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// typeTail returns the last identifier of a type expression, looking through * and package qualifiers.
func typeTail(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.StarExpr:
		return typeTail(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.Ident:
		return e.Name
	}
	return ""
}

func embedsBase(st *ast.StructType) bool {
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 && typeTail(f.Type) == "Base" {
			return true
		}
	}
	return false
}

func constType(s *ast.ValueSpec, i int) *Type {
	if s.Type != nil {
		if t := basicType(typeTail(s.Type)); t != nil {
			return t
		}
		return &Type{Kind: KAny}
	}
	if i < len(s.Values) {
		if bl, ok := s.Values[i].(*ast.BasicLit); ok {
			switch bl.Kind {
			case token.INT:
				return &Type{Kind: KInt, Untyped: true}
			case token.FLOAT:
				return &Type{Kind: KFloat64, Untyped: true}
			case token.STRING:
				return &Type{Kind: KString, Untyped: true}
			}
		}
		if id, ok := s.Values[i].(*ast.Ident); ok && (id.Name == "true" || id.Name == "false") {
			return &Type{Kind: KBool, Untyped: true}
		}
	}
	return &Type{Kind: KAny}
}

func basicType(name string) *Type {
	switch name {
	case "int", "int8", "int16", "int32", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
		return &Type{Kind: KInt, GoSource: name, Unsigned: name[0] == 'u' || name == "byte"}
	case "int64":
		return &Type{Kind: KInt64}
	case "float32":
		return &Type{Kind: KFloat32}
	case "float64":
		return &Type{Kind: KFloat64}
	case "bool":
		return &Type{Kind: KBool}
	case "string":
		return &Type{Kind: KString}
	}
	return nil
}

// typeOf models a Go type expression. Types it cannot model are KInvalid.
func (p *Package) typeOf(e ast.Expr) *Type {
	switch e := e.(type) {
	case *ast.Ident:
		if t := basicType(e.Name); t != nil {
			return t
		}
		if e.Name == "any" {
			return &Type{Kind: KAny}
		}
		if r, ok := p.Records[e.Name]; ok {
			return &Type{Kind: KRecord, Name: r.Name, Rec: r}
		}
		if t, ok := p.Named[e.Name]; ok && !p.Dups[e.Name] {
			return t
		}
	case *ast.ArrayType:
		if e.Len == nil {
			el := p.typeOf(e.Elt)
			if el.Kind == KInvalid {
				break // a list of something the checker cannot model is not modelled
			}
			return &Type{Kind: KSlice, Elem: el}
		}
	case *ast.FuncType:
		if e.Results != nil && len(e.Results.List) > 0 {
			break
		}
		t := &Type{Kind: KFunc}
		if e.Params != nil {
			for _, f := range e.Params.List {
				if _, variadic := f.Type.(*ast.Ellipsis); variadic {
					return &Type{Kind: KInvalid}
				}
				pt := p.typeOf(f.Type)
				if pt.Kind == KInvalid || pt.Kind == KFunc || pt.Kind == KRef || pt.Kind == KProxyRef {
					return &Type{Kind: KInvalid}
				}
				for range max(len(f.Names), 1) {
					t.Params = append(t.Params, pt)
				}
			}
		}
		return t
	case *ast.IndexExpr:
		if s, ok := e.X.(*ast.SelectorExpr); ok && s.Sel.Name == "ProxyRef" {
			if name := typeTail(e.Index); name != "" {
				return &Type{Kind: KProxyRef, Name: name}
			}
		}
	case *ast.SelectorExpr:
		if e.Sel.Name == "Ref" || e.Sel.Name == "ElementRef" {
			return &Type{Kind: KRef}
		}
		if t := p.foreignType(e); t != nil {
			return t
		}
	case *ast.StarExpr:
		if s, ok := e.X.(*ast.SelectorExpr); ok && (s.Sel.Name == "Ref" || s.Sel.Name == "ElementRef") {
			return &Type{Kind: KRef}
		}
		if t := p.typeOf(e.X); t.Kind == KRecord && !t.Ptr {
			pt := *t
			pt.Ptr = true
			return &pt
		}
	}
	return &Type{Kind: KInvalid}
}

// foreignType models pkg.Name when pkg is an import of this package that was loaded as a
// dependency: a struct or a named basic type declared there. Only exported fields of a struct
// are visible, as they are to Go code in this package.
func (p *Package) foreignType(e *ast.SelectorExpr) *Type {
	q, ok := e.X.(*ast.Ident)
	if !ok || !e.Sel.IsExported() {
		return nil
	}
	for _, im := range p.imports {
		for _, d := range p.deps {
			if d.ImportPath != im.path || (im.alias != q.Name && !(im.alias == "" && d.Name == q.Name)) || d.Dups[e.Sel.Name] {
				continue
			}
			if r, ok := d.Records[e.Sel.Name]; ok {
				return p.qualify(&Type{Kind: KRecord, Name: r.Name, Rec: r}, d)
			}
			if t, ok := d.Named[e.Sel.Name]; ok {
				return t
			}
		}
	}
	return nil
}

// qualify rewrites a type declared in package d, as d's own code names it, to the type as seen
// from this package: structs carry d and their exported fields and methods are qualified too.
func (p *Package) qualify(t *Type, d *Package) *Type {
	switch t.Kind {
	case KSlice:
		q := *t
		q.Elem = p.qualify(t.Elem, d)
		return &q
	case KFunc:
		q := *t
		q.Params = make([]*Type, len(t.Params))
		for i, pt := range t.Params {
			q.Params[i] = p.qualify(pt, d)
		}
		return &q
	case KRecord:
		if t.Pkg != nil {
			return t
		}
		key := d.ImportPath + "." + t.Name
		v, ok := p.foreign[key]
		if !ok {
			r := t.Rec
			v = &Record{Name: r.Name, Fields: map[string]*Type{}, Methods: map[string]*Method{}}
			p.foreign[key] = v // before the fields: a struct may contain itself
			for _, n := range r.Order {
				if ast.IsExported(n) {
					v.Fields[n] = p.qualify(r.Fields[n], d)
					v.Order = append(v.Order, n)
				}
			}
			for n, m := range r.Methods {
				qm := *m
				qm.Params = make([]*MethodParam, len(m.Params))
				for i, mp := range m.Params {
					c := *mp
					c.Type = p.qualify(mp.Type, d)
					qm.Params[i] = &c
				}
				if m.Result != nil {
					qm.Result = p.qualify(m.Result, d)
				}
				v.Methods[n] = &qm
			}
		}
		q := *t
		q.Rec, q.Pkg, q.GoSource = v, d, t.Name
		return &q
	}
	return t
}

// fillComponent reads the fields of a component struct.
func (p *Package) fillComponent(c *Component, st *ast.StructType) {
	idx := 0
	for _, fl := range st.Fields.List {
		if len(fl.Names) == 0 {
			continue
		}
		role, required := RolePlain, false
		if fl.Tag != nil {
			tag, _ := strconv.Unquote(fl.Tag.Value)
			parts := strings.Split(tagValue(tag, "oneui"), ",")
			switch parts[0] {
			case "state":
				role = RoleState
			case "param":
				role = RoleParam
			}
			for _, o := range parts[1:] {
				if o == "required" {
					required = true
				}
			}
		}
		t := p.typeOf(fl.Type)
		if t.Kind == KRef || t.Kind == KProxyRef {
			role = RoleRef
		}
		for _, n := range fl.Names {
			f := &Field{Name: n.Name, Type: t, Role: role, Required: required, Exported: n.IsExported()}
			if role == RoleState || role == RoleParam {
				f.Index = idx
				idx++
			}
			c.Fields = append(c.Fields, f)
		}
	}
}

// tagValue extracts key:"value" from a struct tag.
func tagValue(tag, key string) string {
	for tag != "" {
		tag = strings.TrimLeft(tag, " ")
		i := strings.IndexByte(tag, ':')
		if i < 0 || i+1 >= len(tag) || tag[i+1] != '"' {
			return ""
		}
		name := tag[:i]
		rest := tag[i+1:]
		j := 1
		for j < len(rest) && rest[j] != '"' {
			if rest[j] == '\\' {
				j++
			}
			j++
		}
		if j >= len(rest) {
			return ""
		}
		val, err := strconv.Unquote(rest[:j+1])
		if err != nil {
			return ""
		}
		if name == key {
			return val
		}
		tag = rest[j+1:]
	}
	return ""
}

// goSyntaxError turns the first error of a Go parse into a diagnostic with a
// real position and no OUI id, so tools can show it where it happened.
func goSyntaxError(dir, name string, err error) error {
	d := &Diagnostic{File: path.Join(dir, name), Msg: err.Error()}
	var list scanner.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		d.Line, d.Col, d.Msg = list[0].Pos.Line, list[0].Pos.Column, list[0].Msg
	}
	return d
}

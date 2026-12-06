package compiler

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"unicode"

	"recursiveai.org/go/oneui/internal/customname"
)

// Typed element proxies: a struct that describes a custom element so that the compiler can check
// how a template uses it. See the package documentation of oneui for the declaration.

// PropKind is how a proxy property is sent to the host.
type PropKind int

// The kinds of value a property can be set to from markup.
const (
	PropNone   PropKind = iota // a type markup cannot set: a list, a struct, a function
	PropText                   // a string, or a named string type (an enum)
	PropBool                   // a bool
	PropNumber                 // any integer or floating point type
)

// ProxyProp is a property of a proxy.
type ProxyProp struct {
	Name     string // the Go field name
	JS       string // the name the host sets: the `name=` option or the camel-cased Go name
	Kind     PropKind
	Nullable bool // a pointer: the host may be sent null
	ReadOnly bool
	Type     *Type
	// Enum lists the values of a named string type that has typed constants; nil accepts any text.
	Enum []string
	// Named is true when the property has a named string type (an enum), whatever its members.
	Named bool
}

// ProxyEvent is an event of a proxy.
type ProxyEvent struct {
	Name   string // the Go field name
	JS     string // the `name=` option, or "" to match the Go name loosely
	Arg    *Type  // the argument; nil for an event without one
	ArgSrc string // the argument type as written in the proxy's package
	// Bad is true for a field the template cannot subscribe to: a func field, or a Signal of a type
	// the checker cannot model.
	Bad bool
}

// Proxy is the typed description of a custom element.
type Proxy struct {
	Name   string // the Go type name
	Tag    string
	Pkg    *Package
	Slots  []string // declared with //oneui:slot; nil allows every name
	Props  []*ProxyProp
	Events []*ProxyEvent
}

// normName is a name as markup writes it compared loosely: lower case, hyphens and underscores
// removed, so max-items, maxItems and MaxItems are one name.
func normName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '-' || r == '_' {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// jsName is the camel-cased script name of a Go field: MaxItems is maxItems and URLValue is
// urlValue, the way the name of a property is written in script.
func jsName(s string) string {
	rs := []rune(s)
	n := 0
	for n < len(rs) && unicode.IsUpper(rs[n]) {
		n++
	}
	switch {
	case n == 0:
		return s
	case n == len(rs):
		return strings.ToLower(s)
	case n > 1:
		n-- // the last capital starts the next word
	}
	return strings.ToLower(string(rs[:n])) + string(rs[n:])
}

// prop finds the property an attribute names: by Go name or script name, ignoring case and hyphens.
func (px *Proxy) prop(attr string) *ProxyProp {
	want := normName(attr)
	for _, p := range px.Props {
		if normName(p.Name) == want || normName(p.JS) == want {
			return p
		}
	}
	return nil
}

// event finds the event `on:name` names: first one whose script name is exactly name, then, among
// those with no script name, the one whose Go name matches ignoring case and hyphens.
func (px *Proxy) event(name string) *ProxyEvent {
	for _, ev := range px.Events {
		if ev.JS != "" && ev.JS == name {
			return ev
		}
	}
	want := normName(name)
	for _, ev := range px.Events {
		if ev.JS == "" && normName(ev.Name) == want {
			return ev
		}
	}
	return nil
}

// hasSlot reports whether a child may use slot name.
func (px *Proxy) hasSlot(name string) bool {
	if px.Slots == nil {
		return true
	}
	return contains(px.Slots, name)
}

// noteEnum records the string values of constants declared with a named string type, which are the
// members of an enum property.
func (p *Package) noteEnum(s *ast.ValueSpec) {
	if s.Type == nil {
		return
	}
	tn := typeTail(s.Type)
	if tn == "" {
		return
	}
	for i := range s.Names {
		if i >= len(s.Values) {
			continue
		}
		if bl, ok := s.Values[i].(*ast.BasicLit); ok && bl.Kind == token.STRING {
			if v, err := strconv.Unquote(bl.Value); err == nil {
				p.Enums[tn] = append(p.Enums[tn], v)
			}
		}
	}
}

const (
	directiveElement = "//oneui:element"
	directiveSlot    = "//oneui:slot"
)

// loadProxies reads the proxies declared in the package: struct types whose doc comment has a
// //oneui:element line.
func (p *Package) loadProxies(files []*ast.File) {
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, s := range gd.Specs {
				ts := s.(*ast.TypeSpec)
				doc := ts.Doc
				if doc == nil && len(gd.Specs) == 1 {
					doc = gd.Doc
				}
				if doc == nil {
					continue
				}
				var tag string
				var slots []string
				declared := false
				for _, c := range doc.List {
					text := strings.TrimSpace(c.Text)
					switch {
					case strings.HasPrefix(text, directiveElement) && (len(text) == len(directiveElement) || text[len(directiveElement)] == ' '):
						tag = strings.TrimSpace(text[len(directiveElement):])
						declared = true
					case strings.HasPrefix(text, directiveSlot) && (len(text) == len(directiveSlot) || text[len(directiveSlot)] == ' '):
						slots = append(slots, strings.TrimSpace(text[len(directiveSlot):]))
					}
				}
				if !declared {
					continue
				}
				st, isStruct := ts.Type.(*ast.StructType)
				switch {
				case !isStruct || ts.TypeParams != nil:
					p.ProxyErrs = append(p.ProxyErrs, ts.Name.Name+" has //oneui:element but is not a plain struct type")
					continue
				case !customname.Valid(tag):
					p.ProxyErrs = append(p.ProxyErrs, ts.Name.Name+": "+strconv.Quote(tag)+" is not a valid custom element name; write //oneui:element x-name")
					continue
				}
				if _, dup := p.Proxies[tag]; dup {
					p.ProxyErrs = append(p.ProxyErrs, ts.Name.Name+": the tag "+tag+" is already described by another proxy")
					continue
				}
				px := &Proxy{Name: ts.Name.Name, Tag: tag, Pkg: p, Slots: slots}
				p.fillProxy(px, st)
				p.Proxies[tag] = px
			}
		}
	}
}

// fillProxy reads the fields of a proxy struct.
func (p *Package) fillProxy(px *Proxy, st *ast.StructType) {
	for _, fl := range st.Fields.List {
		if len(fl.Names) == 0 {
			continue
		}
		var js string
		readOnly, skip := false, false
		if fl.Tag != nil {
			tag, _ := strconv.Unquote(fl.Tag.Value)
			for _, o := range strings.Split(tagValue(tag, "oneui"), ",") {
				switch {
				case o == "-":
					skip = true
				case o == "readonly":
					readOnly = true
				case strings.HasPrefix(o, "name="):
					js = o[len("name="):]
				}
			}
		}
		if skip {
			continue
		}
		for _, n := range fl.Names {
			if !n.IsExported() {
				continue
			}
			if arg, isSignal := p.signalArg(fl.Type); isSignal {
				ev := &ProxyEvent{Name: n.Name, JS: js}
				if arg != nil {
					ev.Arg, ev.ArgSrc = arg.t, arg.src
					ev.Bad = arg.t == nil
				}
				px.Events = append(px.Events, ev)
				continue
			}
			if _, isFunc := fl.Type.(*ast.FuncType); isFunc {
				px.Events = append(px.Events, &ProxyEvent{Name: n.Name, JS: js, Bad: true})
				continue
			}
			pr := &ProxyProp{Name: n.Name, JS: js, ReadOnly: readOnly}
			if pr.JS == "" {
				pr.JS = jsName(n.Name)
			}
			te := fl.Type
			if s, ok := te.(*ast.StarExpr); ok {
				pr.Nullable, te = true, s.X
			}
			t := p.typeOf(te)
			pr.Type = t
			switch t.Kind {
			case KString:
				pr.Kind = PropText
				if t.Pkg != nil {
					pr.Named = true
					pr.Enum = t.Pkg.Enums[t.GoSource]
				}
			case KBool:
				pr.Kind = PropBool
			case KInt, KInt64, KFloat32, KFloat64:
				pr.Kind = PropNumber
			}
			px.Props = append(px.Props, pr)
		}
	}
}

type sigArg struct {
	t   *Type
	src string
}

// signalArg recognises a field type Signal[T] or oneui.Signal[T]. For struct{} it returns a nil
// argument and true. A T the checker cannot model returns an argument with a nil type.
func (p *Package) signalArg(e ast.Expr) (*sigArg, bool) {
	ix, ok := e.(*ast.IndexExpr)
	if !ok {
		return nil, false
	}
	switch x := ix.X.(type) {
	case *ast.SelectorExpr:
		if x.Sel.Name != "Signal" {
			return nil, false
		}
	case *ast.Ident:
		if x.Name != "Signal" {
			return nil, false
		}
	default:
		return nil, false
	}
	if st, ok := ix.Index.(*ast.StructType); ok && len(st.Fields.List) == 0 {
		return nil, true
	}
	t := p.typeOf(ix.Index)
	switch t.Kind {
	case KString, KBool, KInt, KInt64, KFloat32, KFloat64:
		return &sigArg{t, t.String()}, true
	}
	return &sigArg{nil, ""}, true
}

// proxyFor finds the proxy declared for tag: in the package itself first, then in the packages it
// imports, in the order they were given.
func (g *generator) proxyFor(p *Package, tag string) *Proxy {
	if px, ok := p.Proxies[tag]; ok {
		return px
	}
	for _, l := range g.libs {
		if px, ok := l.Proxies[tag]; ok {
			return px
		}
	}
	return nil
}

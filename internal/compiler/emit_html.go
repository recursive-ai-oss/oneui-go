package compiler

import (
	"sort"
	"strconv"
	"strings"
)

// The HTML renderer: for each component with a template the generator also writes RenderHTML, which
// walks the same checked template as Build but writes markup to an io.Writer, with no nodes and no
// change set. Its output is the canonical serialisation of the reference document after a mount
// (class list first, then the other attributes sorted by name, inline style), with each DOM property
// of a two-way binding written as the HTML attribute with the same meaning. A differential test
// holds it to the document after mapping the document's .name attributes the same way.
//
// Literal markup is escaped here, at generate time, and consecutive literals are written as one
// string; only the bound values are escaped while the program runs.

// voidElements have no end tag and no children in the serialisation (HTML Standard, "Serializing
// HTML fragments": void elements).
var voidElements = words(`area base br col embed hr img input link meta source track wbr`)

// htmlEscText escapes character data: & < > (HTML Standard, "Serializing HTML fragments", escaping
// a string, text mode), except that U+00A0 is written as the character and not as &nbsp;, like the
// reference document does; a parser reads both the same.
func htmlEscText(s string) string {
	if !strings.ContainsAny(s, "&<>") {
		return s
	}
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// htmlEscAttr escapes an attribute value written in double quotes: & " < (HTML Standard, escaping a
// string, attribute mode, with < escaped as the current standard asks).
func htmlEscAttr(s string) string {
	if !strings.ContainsAny(s, `&"<`) {
		return s
	}
	return strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;").Replace(s)
}

// renderHTML emits the RenderHTML method of the component.
func (e *emitter) renderHTML() {
	c := e.c
	e.imp("io")
	e.w("// RenderHTML writes the markup of %s for its current state to w, without creating nodes or\n", c.Name)
	e.w("// change sets: first paint and server-side rendering. It is the primary way to render; the root\n")
	e.w("// function RenderHTML(w, c) of package oneui does the same for a Component held as an interface. See\n")
	e.w("// HTMLRenderer in that package for what the markup contains and when to mount instead. On error the output\n")
	e.w("// is incomplete and the error is the first one w returned. It must not run while a setter of the\n")
	e.w("// same component runs.\n")
	e.w("func (c *%s) RenderHTML(w io.Writer) error {\n", c.Name)
	e.w("h, outer := rt.NewHTML(w)\n")
	e.hblock(c.body)
	e.hflush()
	e.w("if outer {\nreturn h.Close()\n}\nreturn nil\n}\n")
}

// hraw queues literal markup; it is written by the next hflush.
func (e *emitter) hraw(s string) { e.pend.WriteString(s) }

// hflush writes the queued literal markup as one call.
func (e *emitter) hflush() {
	if e.pend.Len() == 0 {
		return
	}
	e.w("h.Raw(%s)\n", strconv.Quote(e.pend.String()))
	e.pend.Reset()
}

// hcode writes Go code between pieces of markup.
func (e *emitter) hcode(format string, args ...any) {
	e.hflush()
	e.w(format, args...)
}

// hvalue writes the text a bound value stands for, escaped for attribute (attr) or character data.
func (e *emitter) hvalue(x *Expr, attr bool) {
	s := e.expr(x)
	t := x.Type
	esc := "h.Text"
	if attr {
		esc = "h.Attr"
	}
	switch {
	case t != nil && t.Kind == KInt && (t.GoSource == "" || t.GoSource == "int"):
		e.hcode("h.Int(%s)\n", s)
	case t != nil && t.Kind == KBool && t.Pkg == nil:
		e.hcode("h.Bool(%s)\n", s)
	case t != nil && t.Kind == KString && t.Pkg == nil:
		e.hcode("%s(%s)\n", esc, s)
	default:
		e.hcode("%s(rt.Format(%s))\n", esc, s)
	}
}

func (e *emitter) hparts(parts []IPart, attr bool) {
	for _, p := range parts {
		switch {
		case p.Expr != nil:
			e.hvalue(p.Expr, attr)
		case attr:
			e.hraw(htmlEscAttr(p.Lit))
		default:
			e.hraw(htmlEscText(p.Lit))
		}
	}
}

func (e *emitter) hblock(items Block) {
	for _, it := range items {
		switch it := it.(type) {
		case StaticText:
			e.hraw(htmlEscText(it.Text))
		case *BoundText:
			e.hparts(it.Parts, false)
		case *Elem:
			e.helem(it)
		case *If:
			for i, b := range it.Branches {
				kw := "if "
				if i > 0 {
					kw = " else if "
				}
				if i == 0 {
					e.hflush()
				}
				e.w("%s%s {\n", kw, e.expr(b.Cond))
				e.hblock(b.Body)
				e.hflush()
				e.w("}")
			}
			if it.HasElse {
				e.w(" else {\n")
				e.hblock(it.Else)
				e.hflush()
				e.w("}")
			}
			e.w("\n")
		case *Each:
			itv, idx := e.id("it"), e.id("i")
			e.hcode("for %s, %s := range %s {\n_, _ = %s, %s\n", idx, itv, e.expr(it.List), idx, itv)
			e.rows = append(e.rows, rowFrame{item: it.Item, index: it.Index, itemGo: itv, idxGo: idx})
			e.hblock(it.Body)
			e.rows = e.rows[:len(e.rows)-1]
			e.hflush()
			e.w("}\n")
		case *Child:
			e.hchild(it)
		case *Slot:
			e.hcode("h.Slot(&c.Base, %q, func() {\n", it.Name)
			e.hblock(it.Fallback)
			e.hflush()
			e.w("})\n")
		}
	}
}

func (e *emitter) hchild(ch *Child) {
	v := e.id("ch")
	typ := ch.Comp.Name
	if ch.Comp.Pkg != e.c.Pkg {
		typ = e.pkgAlias(ch.Comp.Pkg) + "." + typ
	}
	e.hflush()
	e.w("{\n")
	if ch.Comp.Ctor {
		e.w("%s := %s\n", v, ctorCall(typ))
	} else {
		e.w("%s := &%s{}\n", v, typ)
	}
	for _, p := range ch.Params {
		name := p.Field.Name
		switch {
		case p.Callback != nil:
			// A callback is only called by an event, which a rendered page does not have.
		case p.Expr != nil:
			e.w("%s.Set%s(%s)\n", v, name, e.expr(p.Expr))
		case p.Parts != nil:
			e.w("%s.Set%s(%s)\n", v, name, e.paramText(p))
		default:
			e.w("%s.Set%s(%s)\n", v, name, p.Literal)
		}
	}
	if len(ch.Slots) > 0 || ch.Forward != nil {
		e.w("rt.SetHTMLSlots(%s, rt.HTMLSlots{\n", v)
		if ch.Forward != nil {
			e.hforward(ch.Forward)
		}
		for _, sl := range ch.Slots {
			e.w("%q: func(h *rt.HTML) {\n", sl.Name)
			e.hblock(sl.Body)
			e.hflush()
			e.w("},\n")
		}
		e.w("})\n")
	}
	e.w("rt.RenderChild(h, %s)\n}\n", v)
}

// hattr is one attribute slot of an element, written in name order.
type hattr struct {
	name string
	emit func()
}

func (e *emitter) helem(el *Elem) {
	if el.Forward {
		e.htarget(el)
		return
	}
	e.hraw("<" + el.Tag)

	// class: the tokens of the class attribute, then each toggle that is on, once.
	var classAttr *IAttr
	var attrs []hattr
	static := map[string]string{} // static attribute values; the last one written wins
	var staticOrder []string
	var styleStatic [][2]string
	for _, a := range el.Attrs {
		switch {
		case a.Name == "class":
			classAttr = a
		case a.Name == "style":
			decls, _ := parseStaticStyle(a.Static)
			styleStatic = append(styleStatic, decls...)
		case a.Parts == nil:
			if _, dup := static[a.Name]; !dup {
				staticOrder = append(staticOrder, a.Name)
			}
			static[a.Name] = a.Static
		default:
			attrs = append(attrs, e.hdynAttr(a))
		}
	}
	for _, tp := range el.TProps {
		attrs = append(attrs, e.htyped(tp))
	}
	if el.Scoped {
		name := "data-oui-" + e.c.scope
		if _, dup := static[name]; !dup {
			staticOrder = append(staticOrder, name)
		}
		static[name] = ""
	}
	for _, n := range staticOrder {
		name, val := n, static[n]
		attrs = append(attrs, hattr{name, func() { e.hraw(" " + name + `="` + htmlEscAttr(val) + `"`) }})
	}
	e.hclass(classAttr, el.Classes)
	sort.SliceStable(attrs, func(i, j int) bool { return attrs[i].name < attrs[j].name })
	for _, a := range attrs {
		a.emit()
	}
	e.hstyle(styleStatic, el.Styles)

	// DOM properties of two-way bindings, sorted by name.
	binds := append([]*TwoWay(nil), el.Binds...)
	sort.SliceStable(binds, func(i, j int) bool { return binds[i].Prop < binds[j].Prop })
	for _, b := range binds {
		e.hprop(el, b)
	}
	e.hraw(">")
	if !el.SVG && voidElements[el.Tag] {
		return
	}
	if b := textareaValue(el); b != nil {
		// The bound value is the content; template children would be overwritten by it on mount.
		e.hbound(b, false)
	} else {
		e.hblock(el.Children)
	}
	e.hraw("</" + el.Tag + ">")
}

func (e *emitter) hdynAttr(a *IAttr) hattr {
	name := a.Name
	return hattr{name, func() {
		switch {
		case a.Bool:
			e.hcode("if %s {\n", e.expr(a.Parts[0].Expr))
			e.hraw(" " + name + `=""`)
			e.hflush()
			e.w("}\n")
		case len(a.Parts) == 1 && a.Parts[0].Expr != nil && a.Parts[0].Expr.Type != nil && a.Parts[0].Expr.Type.Kind == KString:
			// one string alone: an empty string leaves the attribute out
			v := e.id("v")
			e.hcode("if %s := %s; %s != \"\" {\n", v, e.str(a.Parts[0].Expr), v)
			e.hraw(" " + name + `="`)
			e.hcode("h.Attr(%s)\n", v)
			e.hraw(`"`)
			e.hflush()
			e.w("}\n")
		default:
			e.hraw(" " + name + `="`)
			e.hparts(a.Parts, true)
			e.hraw(`"`)
		}
	}}
}

// hclass writes the class attribute: the tokens of the class attribute of the template, then the
// toggled ones in order, each once.
func (e *emitter) hclass(a *IAttr, toggles []*ClassToggle) {
	if a == nil && len(toggles) == 0 {
		return
	}
	// A static class attribute and toggles that neither repeat nor name one of its tokens is the
	// common case: no token bookkeeping at run time.
	if a != nil && a.Parts == nil || a == nil {
		var tokens []string
		if a != nil {
			tokens = strings.Fields(a.Static)
		}
		seen := map[string]bool{}
		simple := len(tokens) > 0
		for _, t := range tokens {
			seen[t] = true
		}
		for _, t := range toggles {
			if seen[t.Name] || strings.ContainsAny(t.Name, " \t\r\n\f") || t.Name == "" {
				simple = false
			}
			seen[t.Name] = true
		}
		if simple {
			e.hraw(` class="` + htmlEscAttr(strings.Join(tokens, " ")))
			for _, t := range toggles {
				e.hcode("if %s {\n", e.expr(t.Cond))
				e.hraw(" " + htmlEscAttr(t.Name))
				e.hflush()
				e.w("}\n")
			}
			e.hraw(`"`)
			return
		}
		if len(toggles) == 0 {
			if len(tokens) > 0 {
				e.hraw(` class="` + htmlEscAttr(strings.Join(tokens, " ")) + `"`)
			}
			return
		}
	}
	e.hcode("h.ClassOpen()\n")
	if a != nil {
		if a.Parts == nil {
			e.hcode("h.ClassValue(%s)\n", strconv.Quote(a.Static))
		} else {
			e.hcode("h.ClassValue(%s)\n", e.partsString(a.Parts))
		}
	}
	for _, t := range toggles {
		e.hcode("if %s {\nh.ClassOn(%s)\n}\n", e.expr(t.Cond), strconv.Quote(t.Name))
	}
	e.hcode("h.ClassClose()\n")
}

// hstyle writes the inline style: static declarations and bound ones, sorted by property. A bound
// value that is empty leaves its property out (the static one, if the template has both, stays).
func (e *emitter) hstyle(static [][2]string, binds []*StyleBind) {
	if len(static) == 0 && len(binds) == 0 {
		return
	}
	sv := map[string]string{}
	for _, d := range static {
		sv[d[0]] = d[1]
	}
	if len(binds) == 0 {
		props := make([]string, 0, len(sv))
		for p := range sv {
			props = append(props, p)
		}
		sort.Strings(props)
		var parts []string
		for _, p := range props {
			parts = append(parts, htmlEscAttr(p+": "+sv[p]))
		}
		e.hraw(` style="` + strings.Join(parts, "; ") + `"`)
		return
	}
	type item struct {
		prop string
		bind *StyleBind
	}
	var items []item
	for p := range sv {
		items = append(items, item{prop: p})
	}
	for _, b := range binds {
		items = append(items, item{prop: b.Prop, bind: b})
	}
	// A bound property that is also static is one item, the bound one.
	sort.SliceStable(items, func(i, j int) bool { return items[i].prop < items[j].prop })
	e.hcode("h.StyleOpen()\n")
	for i, it := range items {
		if it.bind == nil {
			if i+1 < len(items) && items[i+1].prop == it.prop {
				continue // overridden by a bound value, below
			}
			e.hcode("h.StyleDecl(%s, %s)\n", strconv.Quote(it.prop), strconv.Quote(sv[it.prop]))
			continue
		}
		v := e.id("v")
		val := e.hstr(it.bind.Expr)
		if s, ok := sv[it.prop]; ok {
			e.hcode("%s := %s\nif %s == \"\" {\n%s = %s\n}\nh.StyleDecl(%s, %s)\n", v, val, v, v, strconv.Quote(s), strconv.Quote(it.prop), v)
		} else {
			e.hcode("if %s := %s; %s != \"\" {\nh.StyleDecl(%s, %s)\n}\n", v, val, v, strconv.Quote(it.prop), v)
		}
	}
	e.hcode("h.StyleClose()\n")
}

// hstr is the Go expression for the text of a bound value, as Build writes it.
func (e *emitter) hstr(x *Expr) string { return e.str(x) }

// hprop writes what a two-way binding means as markup. A browser reads content attributes, not
// DOM properties, so the property the binding keeps is written as the attribute that sets its
// initial value (HTML Standard, "The input element": value, checked): value="..." for value, a bare
// checked when the box is checked. A textarea takes its value as content instead (see
// hasTextareaValue), and a select has no attribute that selects an option, so none is written.
func (e *emitter) hprop(el *Elem, b *TwoWay) {
	if b.Prop == "checked" {
		e.hcode("if %s {\n", e.expr(b.Target))
		e.hraw(" checked")
		e.hflush()
		e.w("}\n")
		return
	}
	if el.Tag == "textarea" || el.Tag == "select" {
		return
	}
	e.hraw(` value="`)
	e.hbound(b, true)
	e.hraw(`"`)
}

// hbound writes the text of a two-way binding's value.
func (e *emitter) hbound(b *TwoWay, attr bool) {
	esc := "h.Text"
	if attr {
		esc = "h.Attr"
	}
	if t := b.Target.Type; t.Kind == KInt && (t.GoSource == "" || t.GoSource == "int") {
		e.hcode("h.Int(%s)\n", e.expr(b.Target))
		return
	}
	e.hcode("%s(%s)\n", esc, e.str(b.Target))
}

// textareaValue returns the value binding of a textarea, whose text content is the value.
func textareaValue(el *Elem) *TwoWay {
	if el.Tag != "textarea" {
		return nil
	}
	for _, b := range el.Binds {
		if b.Prop == "value" {
			return b
		}
	}
	return nil
}

// htarget renders a forward-attrs element: its attributes are collected first, so that the
// caller's can be merged into them.
func (e *emitter) htarget(el *Elem) {
	a := e.id("a")
	e.hraw("<" + el.Tag)
	e.hcode("%s := h.NewTarget(&c.Base)\n", a)
	e.htargetAttrs(a, el)
	if el.Scoped {
		e.w("%s.Attr(%q, \"\")\n", a, "data-oui-"+e.c.scope)
	}
	e.w("h.Forward(&c.Base, %s)\n%s.Write(h, %q)\n", a, a, el.Tag)
	e.hraw(">")
	if voidElements[el.Tag] {
		return
	}
	if el.Tag == "textarea" {
		e.hcode("if v, ok := %s.Bound(); ok {\nh.Text(v)\n} else {\n", a)
		if b := textareaValue(el); b != nil {
			e.hbound(b, false)
		} else {
			e.hblock(el.Children)
		}
		e.hflush()
		e.w("}\n")
	} else {
		e.hblock(el.Children)
	}
	e.hraw("</" + el.Tag + ">")
}

// htargetAttrs writes the code that puts the attributes, classes, styles and bound values of el
// into the target a.
func (e *emitter) htargetAttrs(a string, el *Elem) {
	for _, at := range el.Attrs {
		switch {
		case at.Name == "class" && at.Parts == nil:
			e.w("%s.Class(%q)\n", a, at.Static)
		case at.Name == "class":
			e.w("%s.Class(%s)\n", a, e.partsString(at.Parts))
		case at.Name == "style":
			decls, _ := parseStaticStyle(at.Static)
			for _, d := range decls {
				e.w("%s.Style(%q, %q)\n", a, d[0], d[1])
			}
		case at.Parts == nil:
			e.w("%s.Attr(%q, %q)\n", a, at.Name, at.Static)
		case at.Bool:
			e.w("if %s {\n%s.Attr(%q, \"\")\n}\n", e.boolean(at.Parts[0].Expr), a, at.Name)
		case len(at.Parts) == 1 && at.Parts[0].Expr != nil && at.Parts[0].Expr.Type != nil && at.Parts[0].Expr.Type.Kind == KString:
			v := e.id("v")
			e.w("if %s := %s; %s != \"\" {\n%s.Attr(%q, %s)\n}\n", v, e.partsString(at.Parts), v, a, at.Name, v)
		default:
			e.w("%s.Attr(%q, %s)\n", a, at.Name, e.partsString(at.Parts))
		}
	}
	for _, cl := range el.Classes {
		e.w("if %s {\n%s.ClassOn(%q)\n}\n", e.expr(cl.Cond), a, cl.Name)
	}
	for _, st := range el.Styles {
		v := e.id("v")
		e.w("if %s := %s; %s != \"\" {\n%s.Style(%q, %s)\n}\n", v, e.str(st.Expr), v, a, st.Prop, v)
	}
	for _, b := range el.Binds {
		if b.Prop == "checked" {
			e.w("%s.Checked(%s)\n", a, e.boolean(b.Target))
		} else if el.Tag != "textarea" || !el.Forward {
			e.w("%s.Value(%s)\n", a, e.str(b.Target))
		}
	}
}

// hforward writes the slot entries that add a caller's attributes to the child's forward-attrs
// element when a page is rendered.
func (e *emitter) hforward(f *Elem) {
	a := e.id("a")
	e.w("rt.ForwardSlot: func(h *rt.HTML) {\n%s := h.Target()\n_ = %s\n", a, a)
	e.htargetAttrs(a, f)
	e.w("},\n")
	for _, m := range forwardMarks(f) {
		e.w("%s: nil,\n", m)
	}
}

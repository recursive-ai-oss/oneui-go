package compiler

import (
	"fmt"
	"go/ast"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui/internal/customname"
	"recursiveai.org/go/oneui/template"
)

// booleanAttrs are the HTML attributes whose presence is the value: `disabled="{Busy}"` adds or removes them.
var booleanAttrs = words(`alpha allowfullscreen async autofocus autoplay checked controls default defer disabled disablepictureinpicture
	disableremoteplayback formnovalidate hidden inert
	ismap itemscope loop multiple muted nomodule novalidate open playsinline readonly required reversed selected
	webkitdirectory`)

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// block checks a list of sibling nodes.
func (k *checker) block(nodes []template.Node) Block {
	var out Block
	var chain *If // the open if chain, for else and else-if
	for _, n := range nodes {
		switch n := n.(type) {
		case *template.Text:
			if chain != nil && isBlank(n) {
				continue
			}
			chain = nil
			out = append(out, k.text(n)...)
		case *template.Element:
			if n.Tag == "template" {
				it, ch := k.control(n, chain)
				chain = ch
				if it != nil {
					out = append(out, it)
				}
				continue
			}
			chain = nil
			if it := k.element(n); it != nil {
				out = append(out, it)
			}
		}
	}
	return out
}

func isBlank(t *template.Text) bool {
	for _, p := range t.Parts {
		if p.Expr != nil || strings.TrimSpace(p.Lit) != "" {
			return false
		}
	}
	return true
}

// text checks the bindings in a run of text.
func (k *checker) text(t *template.Text) Block {
	var parts []IPart
	bound := false
	for _, p := range t.Parts {
		if p.Expr == nil {
			parts = append(parts, IPart{Lit: p.Lit})
			continue
		}
		x := k.typed(p.Expr)
		k.printable(x, p.Expr)
		parts = append(parts, IPart{Expr: x})
		bound = true
	}
	if !bound {
		var sb strings.Builder
		for _, p := range parts {
			sb.WriteString(p.Lit)
		}
		return Block{StaticText{sb.String()}}
	}
	return Block{&BoundText{Parts: parts}}
}

// printable checks that a value can be written as text.
func (k *checker) printable(x *Expr, te *template.Expr) {
	if x.Node == nil || bad(x.Type) {
		return
	}
	switch x.Type.Kind {
	case KFunc, KVoid, KRef, KProxyRef:
		k.diagPos("OUI0032", exprStart(x), "a %s cannot be written as text", x.Type)
	}
}

// exprStart is the position of the first character of an expression's source.
func exprStart(x *Expr) template.Pos {
	// Src starts right after the brace; skip leading blanks.
	p := x.Start
	for i := 0; i < len(x.Src); i++ {
		c := x.Src[i]
		if c == ' ' || c == '\t' {
			p.Col++
			p.Offset++
		} else if c == '\n' {
			p.Line++
			p.Col = 1
			p.Offset++
		} else if c == '\r' {
			p.Offset++
		} else {
			break
		}
	}
	return p
}

// nodeStart anchors a type error at the root node of the expression.
func (k *checker) typeErrAt(x *Expr, id, format string, args ...any) {
	if x.Node == nil {
		k.diagPos(id, exprStart(x), format, args...)
		return
	}
	off := x.Start.Offset + int(x.Node.Pos()) - 1
	k.diag(id, off, format, args...)
}

// element checks one element or component tag.
func (k *checker) element(el *template.Element) Item {
	tag := el.Tag
	if tag == "slot" {
		return k.slot(el)
	}
	if !k.svg && (tag == "window" || tag == "document") {
		return k.globalElement(el)
	}
	if k.svg || tag == "svg" {
		return k.svgElement(el)
	}
	if isUpper(tag[0]) {
		return k.componentTag(el)
	}
	if forbiddenElements[tag] {
		k.diagPos("OUI0013", el.Pos, "<%s> is not allowed in a component template; use the struct for behaviour and the .css file for styles", tag)
		return nil
	}
	if strings.Contains(tag, "-") {
		return k.customElement(el)
	}
	attrs, ok := htmlElements[tag]
	if !ok {
		k.diagPos("OUI0010", el.Pos, "unknown element <%s>; use an HTML element, or a component name that starts with a capital letter", tag)
		return nil
	}
	e := &Elem{Tag: tag, Pos: el.Pos, Scoped: k.scoped}
	k.attributes(el, e, attrs, false)
	k.fixedValues(el)
	e.Children = k.block(el.Children)
	return e
}

// customElement checks an element whose name contains a hyphen. A valid
// custom element name (HTML Standard, "valid custom element name") makes a
// plain element: attributes are unchecked strings, on: takes any event name and
// the children are light DOM. Any other hyphenated name is OUI0080.
func (k *checker) customElement(el *template.Element) Item {
	if !customname.Valid(el.Tag) {
		k.diagPos("OUI0080", el.Pos, "<%s> is not a valid custom element name; use lower-case letters, digits and hyphens, start with a letter, and avoid the names HTML reserves (annotation-xml, color-profile, font-face, font-face-src, font-face-uri, font-face-format, font-face-name, missing-glyph)", el.Tag)
		return nil
	}
	e := &Elem{Tag: el.Tag, Pos: el.Pos, Scoped: k.scoped}
	k.custom = true
	if px := k.g.proxyFor(k.comp.Pkg, el.Tag); px != nil {
		e.Proxy, k.proxy = px, px
		k.checkSlots(el, px)
	}
	k.attributes(el, e, nil, false)
	k.custom, k.proxy = false, nil
	e.Children = k.block(el.Children)
	return e
}

func (k *checker) svgElement(el *template.Element) Item {
	own, ok := svgElements[el.Tag]
	if !ok {
		k.diagPos("OUI0013", el.Pos, "<%s> is not allowed inside <svg>; use the shapes listed in the markup guide, and put text in an HTML element beside the icon", el.Tag)
		return nil
	}
	e := &Elem{Tag: el.Tag, SVG: true, Pos: el.Pos, Scoped: false}
	saved := k.svg
	k.svg = true
	k.attributes(el, e, own, true)
	e.Children = k.block(el.Children)
	k.svg = saved
	return e
}

// attributes checks every attribute of a plain element.
func (k *checker) attributes(el *template.Element, e *Elem, own map[string]bool, svg bool) {
	typeAttr := k.intoType
	if a, ok := el.Attr("type"); ok && len(a.Value) == 1 && a.Value[0].Expr == nil {
		typeAttr = a.Value[0].Lit
	}
	for i := range el.Attrs {
		a := &el.Attrs[i]
		name := a.Name
		switch {
		case name == "forward-attrs":
			if k.rows > 0 {
				k.diagPos("OUI0088", a.Pos, "forward-attrs goes on one element, not on a row of a list")
				continue
			}
			if a.HasValue || svg || k.custom || k.forwarded || k.into != "" {
				k.diagPos("OUI0088", a.Pos, "write forward-attrs once, with no value, on the HTML element that receives the caller's attributes")
				continue
			}
			k.forwarded, e.Forward = true, true
		case strings.Contains(name, ":"):
			k.directive(el, e, a, typeAttr)
		case name == "ref":
			k.ref(e, a)
		case name == "style":
			k.styleAttr(e, a)
		case k.proxy != nil:
			k.proxyAttr(e, a)
		default:
			if len(name) > 2 && strings.HasPrefix(name, "on") && eventPayload[name[2:]] != "" && !svg && !k.custom {
				k.diagPos("OUI0014", a.Pos, "write on:%s=\"Handler\" instead of the HTML attribute %s", name[2:], name)
				continue
			}
			if !k.attrAllowed(name, own, svg) && k.into != "" {
				k.diagPos("OUI0089", a.Pos, "%s has no attribute %s; it is not a parameter either", k.into, name)
				continue
			}
			if !k.attrAllowed(name, own, svg) {
				k.diagPos("OUI0011", a.Pos, "<%s> has no attribute %s; check the spelling (data-* and aria-* are always allowed)", el.Tag, name)
				continue
			}
			e.Attrs = append(e.Attrs, k.plainAttr(a))
		}
	}
}

func (k *checker) attrAllowed(name string, own map[string]bool, svg bool) bool {
	if k.custom {
		return true
	}
	if strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-") {
		return true
	}
	if svg {
		return own[name] || svgPresentation[name] || svgCommon[name]
	}
	return own[name] || globalAttrs[name]
}

// plainAttr checks the value of an ordinary attribute.
func (k *checker) plainAttr(a *template.Attr) *IAttr {
	ia := &IAttr{Name: a.Name, Has: a.HasValue}
	if !a.HasValue {
		return ia
	}
	bound := false
	for _, p := range a.Value {
		if p.Expr == nil {
			ia.Parts = append(ia.Parts, IPart{Lit: p.Lit})
			continue
		}
		x := k.typed(p.Expr)
		k.printable(x, p.Expr)
		ia.Parts = append(ia.Parts, IPart{Expr: x})
		bound = true
	}
	if !bound {
		var sb strings.Builder
		for _, p := range ia.Parts {
			sb.WriteString(p.Lit)
		}
		ia.Static, ia.Parts = sb.String(), nil
		return ia
	}
	if len(ia.Parts) == 1 && ia.Parts[0].Expr != nil && ia.Parts[0].Expr.Type != nil && ia.Parts[0].Expr.Type.Kind == KBool && booleanAttrs[a.Name] {
		ia.Bool = true
	}
	return ia
}

// singleExpr returns the one expression an attribute value consists of.
func singleExpr(a *template.Attr) *template.Expr {
	if a.HasValue && len(a.Value) == 1 && a.Value[0].Expr != nil {
		return a.Value[0].Expr
	}
	return nil
}

func (k *checker) directive(el *template.Element, e *Elem, a *template.Attr, typeAttr string) {
	i := strings.IndexByte(a.Name, ':')
	prefix, rest := a.Name[:i], a.Name[i+1:]
	restPos := a.Pos
	restPos.Col += len([]rune(prefix)) + 1
	restPos.Offset += i + 1
	switch prefix {
	case "on":
		k.listener(e, a, rest, restPos)
	case "bind":
		k.bind(el, e, a, rest, typeAttr)
	case "class":
		te := singleExpr(a)
		if te == nil || rest == "" {
			k.diagPos("OUI0030", a.Pos, "write class:%s=\"{condition}\"", rest)
			return
		}
		x := k.typed(te)
		if x.Node != nil && !bad(x.Type) && x.Type.Kind != KBool && x.Type.Kind != KAny {
			k.typeErrAt(x, "OUI0032", "a class condition must be a bool, not %s", x.Type)
			return
		}
		e.Classes = append(e.Classes, &ClassToggle{Name: rest, Cond: x})
	case "style":
		if lit, ok := literalValue(a); ok && rest != "" {
			// A plain value is the same as the property in a static style attribute.
			if id, msg := template.CheckDecl(rest, lit); id != "" {
				k.diagPos(id, a.ValuePos, "%s", msg)
				return
			}
			if id, msg := template.CheckValue(rest, lit); id != "" {
				k.newDiag(id, a.ValuePos, "%s", msg)
			}
			addStaticStyle(e, rest+": "+lit)
			return
		}
		te := singleExpr(a)
		if te == nil || rest == "" {
			k.diagPos("OUI0030", a.Pos, "write style:%s=\"{value}\"", rest)
			return
		}
		if id, msg := template.CheckDecl(rest, "inherit"); id != "" {
			k.diagPos(id, restPos, "%s", msg)
			return
		}
		x := k.typed(te)
		k.printable(x, te)
		e.Styles = append(e.Styles, &StyleBind{Prop: rest, Expr: x})
	default:
		k.diagPos("OUI0012", a.Pos, "unknown directive prefix %q; the directives are on:, bind:, class: and style:", prefix)
	}
}

func (k *checker) listener(e *Elem, a *template.Attr, event string, eventPos template.Pos) {
	if k.proxy != nil {
		if ev := k.proxy.event(event); ev != nil {
			k.proxyListener(e, a, ev, eventPos)
			return
		}
		if _, dom := eventPayload[event]; !dom {
			k.diagPos("OUI0082", eventPos, "%s declares no event %q; declare `%s oneui.Signal[...]` on %s (its events: %s), or listen for a standard DOM event", k.proxy.Name, event, exportName(event), k.proxy.Name, k.proxy.eventList())
			return
		}
	}
	payload, ok := eventPayload[event]
	if own, found := globalEvents[k.global][event]; found {
		payload, ok = own, true
	}
	if !ok && k.custom && event != "" {
		// Custom elements raise events of any name; the payload is the plain DOM event.
		payload, ok = "DomEvent", true
	}
	if !ok {
		k.diagPos("OUI0020", eventPos, "unknown DOM event %q", event)
		return
	}
	l := &Listener{Event: event, Pos: a.ValuePos}
	if te := singleExpr(a); te != nil {
		if st := k.parseStmts(te); st != nil {
			l.Inline = st
			e.Listen = append(e.Listen, l)
		}
		return
	}
	if !a.HasValue || len(a.Value) != 1 || a.Value[0].Expr != nil {
		k.diagPos("OUI0021", a.ValuePos, "on:%s needs a method name or {statements}", event)
		return
	}
	name := strings.TrimSpace(a.Value[0].Lit)
	m, ok := k.comp.Methods[name]
	if !ok {
		k.diagPos("OUI0021", a.ValuePos, "%s has no method %s; declare it, or write a statement in braces: on:%s=\"{count++}\"", k.comp.Name, name, event)
		return
	}
	l.Method = m
	switch {
	case m.Results != 0:
		k.diagPos("OUI0022", a.ValuePos, "handler %s must not return a value", name)
		return
	case len(m.Params) == 0:
	case len(m.Params) == 1 && (m.Params[0].TypeName == payload || m.Params[0].TypeName == "DomEvent" || m.Params[0].TypeName == "Event"):
		l.Payload = true
	default:
		k.diagPos("OUI0022", a.ValuePos, "handler %s must be func() or take the event: func(e *oneui.Event); a parameter type named for another kind of event (%s is the kind of %s) is rejected", name, payload, event)
		return
	}
	e.Listen = append(e.Listen, l)
}

func (k *checker) bind(el *template.Element, e *Elem, a *template.Attr, prop, typeAttr string) {
	okElem := false
	event := "input"
	switch prop {
	case "value":
		okElem = el.Tag == "input" || el.Tag == "textarea" || el.Tag == "select"
		if el.Tag == "select" {
			event = "change"
		}
	case "checked":
		okElem = el.Tag == "input" && (typeAttr == "checkbox" || typeAttr == "radio")
		event = "change"
	}
	if !okElem {
		k.diagPos("OUI0040", a.Pos, "bind:%s cannot be used on <%s>; bind:value goes on input, textarea and select, bind:checked on checkbox and radio inputs", prop, el.Tag)
		return
	}
	if !a.HasValue || len(a.Value) != 1 {
		k.diagPos("OUI0041", a.ValuePos, "bind:%s needs a state field to assign", prop)
		return
	}
	// The target is bare text, or braced (bind:value="{Name}"); parse it as a Go expression at the
	// value's position.
	var te *template.Expr
	vp := a.ValuePos
	if a.Value[0].Expr != nil {
		te = a.Value[0].Expr
		vp = te.Start
	} else {
		text := a.Value[0].Lit
		lead := len(text) - len(strings.TrimLeft(text, " \t"))
		vp.Col += lead
		vp.Offset += lead
		te = &template.Expr{Src: strings.TrimSpace(text), Start: vp, Open: a.ValuePos, Close: a.ValuePos}
	}
	n, c := k.parseExpr(te)
	if n == nil {
		return
	}
	x := &Expr{Src: te.Src, Node: n, Start: vp, Rows: c.rows, Uses: c.uses, Imports: c.imps, Fset: c.fset}
	var tw *TwoWay
	if id, isID := n.(*ast.Ident); isID {
		f := k.comp.field(id.Name)
		if _, _, row := k.sc.find(id.Name); row || f == nil || (f.Role != RoleState && f.Role != RoleParam) {
			if f != nil || row {
				k.diagPos("OUI0041", vp, "%s cannot be assigned: bind a state field", id.Name)
				return
			}
			_, isMethod := k.comp.Methods[id.Name]
			_, isConst := k.comp.Pkg.Consts[id.Name]
			if isMethod || isConst {
				k.diagPos("OUI0041", vp, "%s cannot be assigned: bind a state field", id.Name)
				return
			}
			k.diag("OUI0031", k.offOf(c, id.Pos()), "%s is not a field of %s", id.Name, k.comp.Name)
			return
		}
		x.Type = f.Type
		c.uses[id] = UseField
		x.Deps = 1 << uint(f.Index)
		tw = &TwoWay{Prop: prop, Target: x, Field: f, Event: event, Kind: f.Type.Kind}
	} else {
		sel, isSel := n.(*ast.SelectorExpr)
		if isSel {
			x.Type = k.typeOf(c, sel)
			if bad(x.Type) {
				return
			}
			if root, ok := sel.X.(*ast.Ident); ok {
				if _, _, row := k.sc.find(root.Name); row {
					tw = &TwoWay{Prop: prop, Target: x, Event: event, Kind: x.Type.Kind}
				}
			}
		}
		if tw == nil {
			k.diagPos("OUI0041", vp, "the target of bind:%s must be assignable: a state field or a field of a list row", prop)
			return
		}
	}
	want := KString
	if prop == "checked" {
		want = KBool
	}
	if tw.Kind != want && !(prop == "value" && (x.Type.numeric())) {
		k.diagPos("OUI0032", vp, "bind:%s needs a %s target, not %s", prop, map[Kind]string{KString: "string", KBool: "bool"}[want], x.Type)
		return
	}
	e.Binds = append(e.Binds, tw)
}

func (k *checker) ref(e *Elem, a *template.Attr) {
	te := singleExpr(a)
	if te == nil {
		k.diagPos("OUI0070", a.Pos, "write ref=\"{Member}\" with the name of an ElementRef field")
		return
	}
	n, c := k.parseExpr(te)
	if n == nil {
		return
	}
	id, ok := n.(*ast.Ident)
	if !ok {
		k.rowRef(e, a, te, n)
		return
	}
	f := k.comp.field(id.Name)
	if f == nil {
		k.diag("OUI0031", k.offOf(c, id.Pos()), "%s is not a field of %s; declare `%s %s`", id.Name, k.comp.Name, id.Name, refTypeFor(e))
		return
	}
	if !refMatches(e, f.Type) {
		k.diag("OUI0032", k.offOf(c, id.Pos()), "%s is a %s; <%s> needs a %s", id.Name, f.Type, e.Tag, refTypeFor(e))
		return
	}
	e.Ref = f
}

// rowRef checks ref="{row.Field}" inside an each block: the element is bound to an ElementRef
// field of the row's item, one reference per row. The item must be a pointer to a struct, so
// that the field is the one in the caller's list and not in a copy.
func (k *checker) rowRef(e *Elem, a *template.Attr, te *template.Expr, n ast.Expr) {
	sel, ok := n.(*ast.SelectorExpr)
	root := ast.Expr(sel)
	for ok {
		root = sel.X
		sel, ok = root.(*ast.SelectorExpr)
	}
	rid, isIdent := root.(*ast.Ident)
	if !isIdent {
		k.diagPos("OUI0070", a.Pos, "ref takes the name of one ElementRef field, or a field of the item of an each block (ref=\"{item.Ref}\")")
		return
	}
	rt, kind, found := k.sc.find(rid.Name)
	if !found || kind != UseRow {
		k.diagPos("OUI0070", a.Pos, "ref takes the name of one ElementRef field, or a field of the item of an each block (ref=\"{item.Ref}\")")
		return
	}
	x := k.typed(te)
	if bad(x.Type) {
		return
	}
	if !refMatches(e, x.Type) {
		k.diagPos("OUI0032", a.Pos, "%s is a %s; <%s> needs a %s", strings.TrimSpace(te.Src), x.Type, e.Tag, refTypeFor(e))
		return
	}
	if rt.Kind != KRecord || !rt.Ptr {
		k.diagPos("OUI0070", a.Pos, "ref=\"{%s}\" needs the items of the list to be pointers (a list of *%s), so the reference is the one in your list and not in a copy", strings.TrimSpace(te.Src), rt)
		return
	}
	e.RefExpr = x
}

// styleAttr checks a style attribute: static declarations only.
func (k *checker) styleAttr(e *Elem, a *template.Attr) {
	for _, p := range a.Value {
		if p.Expr != nil {
			k.diagPos("OUI0015", a.Pos, "style=\"...\" cannot contain {...}; bind one property at a time with style:color=\"{expr}\"")
			return
		}
	}
	ia := &IAttr{Name: "style", Has: true}
	var sb strings.Builder
	for _, p := range a.Value {
		sb.WriteString(p.Lit)
	}
	text := sb.String()
	decls, perr := template.ParseInline(text)
	for _, er := range template.Errors(perr) {
		k.diagAtValue(a, er.Offset, er.ID, er.Msg)
	}
	for _, d := range decls {
		if id, msg := template.CheckDecl(d.Name, d.Value); id != "" {
			off := d.Pos.Offset
			if id == "OUI0102" {
				off = d.ValuePos.Offset
			}
			k.diagAtValue(a, off, id, msg)
		} else if id, msg := template.CheckValue(d.Name, d.Value); id != "" {
			before := len(k.g.diags)
			k.diagAtValue(a, d.ValuePos.Offset, id, msg)
			k.g.markNew(before)
		}
	}
	ia.Static = text
	for _, o := range e.Attrs {
		if o.Name == "style" && o.Parts == nil {
			// Written beside style:prop="value": one style attribute holds both.
			o.Static += "; " + text
			return
		}
	}
	e.Attrs = append(e.Attrs, ia)
}

// literalValue returns the text of an attribute whose value has no {expression}.
func literalValue(a *template.Attr) (string, bool) {
	if !a.HasValue || len(a.Value) != 1 || a.Value[0].Expr != nil || strings.TrimSpace(a.Value[0].Lit) == "" {
		return "", false
	}
	return strings.TrimSpace(a.Value[0].Lit), true
}

// addStaticStyle appends one declaration to the element's static style attribute.
func addStaticStyle(e *Elem, decl string) {
	for _, o := range e.Attrs {
		if o.Name == "style" && o.Parts == nil {
			o.Static += "; " + decl
			return
		}
	}
	e.Attrs = append(e.Attrs, &IAttr{Name: "style", Has: true, Static: decl})
}

// diagAtValue reports at an offset inside an attribute value. It is exact when the value has no
// entities or {{ }} escapes, which is the case for any declaration the checker can reach.
func (k *checker) diagAtValue(a *template.Attr, off int, id, msg string) {
	k.diag(id, a.ValuePos.Offset+off, "%s", msg)
}

// slot checks a <slot> element.
func (k *checker) slot(el *template.Element) Item {
	if k.svg {
		k.diagPos("OUI0013", el.Pos, "<slot> is not allowed inside <svg>")
		return nil
	}
	s := &Slot{}
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if a.Name != "name" {
			k.diagPos("OUI0011", a.Pos, "<slot> has no attribute %s; it takes name", a.Name)
			continue
		}
		if a.HasValue && len(a.Value) == 1 && a.Value[0].Expr == nil {
			s.Name = a.Value[0].Lit
		} else if a.HasValue && len(a.Value) == 0 {
			s.Name = ""
		} else {
			k.diagPos("OUI0011", a.Pos, "the slot name is plain text")
		}
	}
	s.Fallback = k.block(el.Children)
	return s
}

// ---- control blocks ---------------------------------------------------------------------------

func (k *checker) control(el *template.Element, chain *If) (Item, *If) {
	has := func(n string) (*template.Attr, bool) { return el.Attr(n) }
	ifA, hasIf := has("if")
	elseA, hasElse := has("else")
	elifA, hasElif := has("else-if")
	eachA, hasEach := has("each")
	slotA, hasSlot := has("slot")
	switch {
	case hasIf:
		te := singleExpr(ifA)
		if te == nil {
			k.diagPos("OUI0052", ifA.Pos, "write if=\"{condition}\"")
			return nil, nil
		}
		cond := k.condition(te)
		br := &Branch{Cond: cond}
		it := &If{Branches: []*Branch{br}}
		br.Body = k.block(el.Children)
		return it, it
	case hasElif:
		if chain == nil || chain.HasElse {
			k.diagPos("OUI0050", elifA.Pos, "else-if must come directly after a <template if> or <template else-if> sibling")
			return nil, nil
		}
		te := singleExpr(elifA)
		if te == nil {
			k.diagPos("OUI0052", elifA.Pos, "write else-if=\"{condition}\"")
			return nil, chain
		}
		br := &Branch{Cond: k.condition(te)}
		br.Body = k.block(el.Children)
		chain.Branches = append(chain.Branches, br)
		return nil, chain
	case hasElse:
		if chain == nil || chain.HasElse {
			k.diagPos("OUI0050", elseA.Pos, "else must come directly after a <template if> or <template else-if> sibling")
			return nil, nil
		}
		chain.HasElse = true
		chain.Else = k.block(el.Children)
		return nil, nil
	case hasEach:
		return k.each(el, eachA), nil
	case hasSlot:
		k.diagPos("OUI0052", el.Pos, "<template slot=%q> belongs directly inside a component tag", plainValue(slotA))
		return nil, nil
	}
	k.diagPos("OUI0052", el.Pos, "<template> needs if, else-if, else or each; give it a condition in braces")
	return nil, nil
}

func (k *checker) condition(te *template.Expr) *Expr {
	x := k.typed(te)
	if x.Node != nil && !bad(x.Type) && x.Type.Kind != KBool && x.Type.Kind != KAny {
		k.typeErrAt(x, "OUI0032", "a condition must be a bool, not %s", x.Type)
	}
	return x
}

func (k *checker) each(el *template.Element, eachA *template.Attr) Item {
	te := singleExpr(eachA)
	if te == nil {
		k.diagPos("OUI0051", eachA.Pos, "write each=\"{Items}\" with the list in braces")
		return nil
	}
	itemA, hasItem := el.Attr("item")
	keyA, hasKey := el.Attr("key")
	idxA, hasIdx := el.Attr("index")
	if !hasItem || !hasKey {
		k.diagPos("OUI0051", el.Pos, "each needs item and key: <template each=\"{Items}\" item=\"x\" key=\"{x.ID}\">")
		return nil
	}
	list := k.typed(te)
	if list.Node != nil && !bad(list.Type) && list.Type.Kind != KSlice && list.Type.Kind != KAny {
		k.typeErrAt(list, "OUI0032", "each needs a list, not %s", list.Type)
		return nil
	}
	item := plainValue(itemA)
	if item == "" || !isIdentName(item) {
		k.diagPos("OUI0051", itemA.Pos, "item is the name of the row variable")
		return nil
	}
	idx := ""
	if hasIdx {
		idx = plainValue(idxA)
		if idx == "" || !isIdentName(idx) {
			k.diagPos("OUI0051", idxA.Pos, "index is the name of the index variable")
			return nil
		}
	}
	keyE := singleExpr(keyA)
	if keyE == nil {
		k.diagPos("OUI0051", keyA.Pos, "write key=\"{x.ID}\" with the key in braces")
		return nil
	}
	elem := &Type{Kind: KAny}
	if list.Type != nil && list.Type.Kind == KSlice {
		elem = list.Type.Elem
	}
	vars := map[string]*Type{item: elem}
	if idx != "" {
		vars[idx] = &Type{Kind: KInt}
	}
	saved := k.sc
	k.sc = &scope{parent: saved, vars: vars, kind: UseRow}
	key := k.typed(keyE)
	if key.Node != nil && !bad(key.Type) && constantKey(key) {
		k.g.add(Diagnostic{ID: "OUI0051", Warn: true, File: k.file, Line: keyA.Pos.Line, Col: keyA.Pos.Col,
			Msg: fmt.Sprintf("key={%s} is the same for every row, so a list of two or more items fails with a duplicate key: build it from %s", key.Src, item)})
	}
	k.rows++
	body := k.block(el.Children)
	k.rows--
	k.sc = saved
	return &Each{List: list, Item: item, Index: idx, Key: key, Elem: elem, Body: body}
}

func plainValue(a *template.Attr) string {
	if a.HasValue && len(a.Value) == 1 && a.Value[0].Expr == nil {
		return strings.TrimSpace(a.Value[0].Lit)
	}
	return ""
}

func isIdentName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return s != "_"
}

// ---- components -------------------------------------------------------------------------------

func (k *checker) componentTag(el *template.Element) Item {
	c, status := k.g.lookup(k.comp.Pkg, el.Tag)
	switch status {
	case lookupAmbiguous:
		k.diagPos("OUI0064", el.Pos, "two referenced packages declare a component named %s; rename one, or declare %s in this package to choose it", el.Tag, el.Tag)
		return nil
	case lookupMissing:
		k.diagPos("OUI0010", el.Pos, "unknown component <%s>; declare a component struct %s or use an HTML element", el.Tag, el.Tag)
		return nil
	}
	ch := &Child{Comp: c, Pos: el.Pos}
	seen := map[string]bool{}
	var extra []template.Attr
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if a.Name == "ref" {
			k.diagPos("OUI0070", a.Pos, "ref goes on elements, not components")
			continue
		}
		if a.Name == "forward-attrs" {
			k.diagPos("OUI0088", a.Pos, "forward-attrs goes on an HTML element in a component's template, not on a component tag")
			continue
		}
		f := c.field(a.Name)
		if (f == nil || f.Role != RoleParam) && c.ForwardTag != "" {
			if p := c.paramFold(a.Name); p != nil {
				k.diagPos("OUI0089", a.Pos, "%s differs only in case from the parameter %s of %s; write %s", a.Name, p.Name, c.Name, p.Name)
				continue
			}
			extra = append(extra, *a)
			continue
		}
		if f == nil || f.Role != RoleParam {
			k.diagPos("OUI0060", a.Pos, "%s has no parameter %s; mark the field `oneui:\"param\"`", c.Name, a.Name)
			continue
		}
		seen[a.Name] = true
		if p := k.childParam(c, f, a); p != nil {
			ch.Params = append(ch.Params, p)
		}
	}
	for _, f := range c.Fields {
		if f.Role == RoleParam && f.Required && !seen[f.Name] {
			k.diagPos("OUI0061", el.Pos, "%s needs the parameter %s", c.Name, f.Name)
		}
	}
	if len(extra) > 0 {
		ch.Forward = k.forwardedAttrs(c, el, extra)
	}
	// slot content
	var def []template.Node
	fills := map[string]*SlotFill{}
	var order []string
	for _, n := range el.Children {
		if t, ok := n.(*template.Element); ok && t.Tag == "template" {
			if sa, has := t.Attr("slot"); has {
				name := plainValue(sa)
				if !c.Hand && !contains(c.Slots, name) {
					k.diagPos("OUI0063", sa.Pos, "%s has no slot %q; use a name from its <slot name=\"...\">", c.Name, name)
					continue
				}
				f := fills[name]
				if f == nil {
					f = &SlotFill{Name: name}
					fills[name] = f
					order = append(order, name)
				}
				f.Body = append(f.Body, k.block(t.Children)...)
				continue
			}
		}
		def = append(def, n)
	}
	if len(def) > 0 {
		b := k.block(def)
		if len(b) > 0 {
			f := fills[""]
			if f == nil {
				f = &SlotFill{}
				fills[""] = f
				order = append([]string{""}, order...)
			}
			f.Body = append(f.Body, b...)
		}
	}
	for _, n := range order {
		ch.Slots = append(ch.Slots, fills[n])
	}
	return ch
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (k *checker) childParam(child *Component, f *Field, a *template.Attr) *ChildParam {
	p := &ChildParam{Field: f}
	if !a.HasValue {
		if f.Type.Kind == KBool {
			p.Literal = "true"
			return p
		}
		k.diagPos("OUI0062", a.Pos, "%s needs a value", a.Name)
		return nil
	}
	if te := singleExpr(a); te != nil {
		if f.Type.Kind == KFunc {
			ft := f.Type
			if child != nil && child.Pkg != nil && k.comp.Pkg != nil && child.Pkg != k.comp.Pkg {
				ft = k.comp.Pkg.qualify(ft, child.Pkg)
			}
			return k.callbackParam(p, ft, te)
		}
		x := k.typed(te)
		if x.Node == nil {
			return nil
		}
		if bad(x.Type) {
			return nil
		}
		// The parameter's type is written in the child's package; the value's type is seen from this
		// one. Bring the parameter's struct types into this package's view so one type has one identity.
		want := f.Type
		if child != nil && child.Pkg != nil && k.comp.Pkg != nil && child.Pkg != k.comp.Pkg {
			want = k.comp.Pkg.qualify(want, child.Pkg)
		}
		if !assignable(want, x.Type) {
			k.typeErrAt(x, "OUI0032", "parameter %s is a %s, not %s", f.Name, want, x.Type)
			return nil
		}
		p.Expr = x
		return p
	}
	hasExpr := false
	for _, pt := range a.Value {
		if pt.Expr != nil {
			hasExpr = true
		}
	}
	if hasExpr {
		if f.Type.Kind != KString {
			k.diagPos("OUI0062", a.Pos, "text with bindings only fits a string parameter; %s is a %s: use %s=\"{expr}\"", f.Name, f.Type, f.Name)
			return nil
		}
		for _, pt := range a.Value {
			if pt.Expr == nil {
				p.Parts = append(p.Parts, IPart{Lit: pt.Lit})
				continue
			}
			x := k.typed(pt.Expr)
			k.printable(x, pt.Expr)
			p.Parts = append(p.Parts, IPart{Expr: x})
		}
		return p
	}
	var sb strings.Builder
	for _, pt := range a.Value {
		sb.WriteString(pt.Lit)
	}
	lit, ok := convertLiteral(f.Type, sb.String())
	if !ok {
		k.diagPos("OUI0062", a.Pos, "%q cannot be a %s; use %s=\"{expr}\" for anything else", sb.String(), f.Type, f.Name)
		return nil
	}
	p.Literal = lit
	return p
}

// convertLiteral converts the text of an attribute to a Go literal of the parameter's type.
func convertLiteral(t *Type, s string) (string, bool) {
	switch t.Kind {
	case KString:
		return strconv.Quote(s), true
	case KBool:
		if s == "true" || s == "false" {
			return s, true
		}
	case KInt, KInt64:
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return strconv.FormatInt(n, 10), true
		}
	case KFloat32, KFloat64:
		if isDecimal(s) {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return strconv.FormatFloat(f, 'g', -1, 64), true
			}
		}
	case KAny:
		return strconv.Quote(s), true
	}
	return "", false
}

func isDecimal(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c == '.' || c == '-' || c == '+' || c == 'e' || c == 'E') {
			return false
		}
	}
	return true
}

// callbackParam checks `{func() { Method(args) }}`.
func (k *checker) callbackParam(p *ChildParam, ft *Type, te *template.Expr) *ChildParam {
	n, c := k.parseExpr(te)
	if n == nil {
		return nil
	}
	fl, ok := n.(*ast.FuncLit)
	want := ft.Params
	if ok && fl.Type.Results == nil && len(fl.Type.Params.List) > 0 {
		// func(a, b string): one name per argument, each type written as the parameter's own type
		var names []string
		var tails []string
		var written []*Type
		for _, f := range fl.Type.Params.List {
			for _, id := range f.Names {
				names = append(names, id.Name)
				tails = append(tails, typeTail(f.Type))
				written = append(written, k.comp.Pkg.typeOf(f.Type))
			}
			if len(f.Names) == 0 {
				ok = false
			}
		}
		if ok && len(names) == len(want) {
			vars := map[string]*Type{}
			for i, nm := range names {
				if nm == "_" || vars[nm] != nil || tails[i] != want[i].String() && !identicalType(written[i], want[i]) {
					ok = false
					break
				}
				vars[nm] = want[i]
			}
			if ok {
				saved := k.sc
				k.sc = &scope{parent: saved, vars: vars, kind: UseLocal}
				defer func() { k.sc = saved }()
				p.CallbackArgs = names
			}
		} else {
			ok = false
		}
	} else if ok && len(want) != 0 {
		ok = false
	}
	if !ok || fl.Type.Results != nil || (len(p.CallbackArgs) == 0 && len(fl.Type.Params.List) != 0) {
		k.diag("OUI0032", k.offOf(c, n.Pos()), "%s is a callback: write {%s { Method(args) }}", p.Field.Name, ft)
		return nil
	}
	c.event = false
	c.writes = map[ast.Stmt]*Write{}
	p.Callback = k.stmts(c, te.Src, fl.Body.List)
	p.Callback.Pos = te.Start
	return p
}

// identicalType reports whether two modelled types are one Go type.
func identicalType(a, b *Type) bool {
	if a == nil || b == nil || a.Kind != b.Kind || a.Kind == KInvalid || a.Ptr != b.Ptr || a.Pkg != b.Pkg {
		return false
	}
	switch a.Kind {
	case KSlice:
		return identicalType(a.Elem, b.Elem)
	case KRecord:
		return a.Name == b.Name
	}
	return a.GoSource == b.GoSource
}

// constantKey reports whether a key expression cannot differ between two rows: it reads neither
// row variable and calls nothing.
func constantKey(x *Expr) bool {
	if len(x.Rows) > 0 {
		return false
	}
	for _, u := range x.Uses {
		if u == UseMethod || u == UseComputed {
			return false
		}
	}
	calls := false
	ast.Inspect(x.Node, func(n ast.Node) bool {
		_, call := n.(*ast.CallExpr)
		calls = calls || call
		return !calls
	})
	return !calls
}

// forwardedAttrs checks what a caller writes on a component tag for the component's
// forward-attrs element, as attributes and directives of that element with the caller's names.
func (k *checker) forwardedAttrs(c *Component, el *template.Element, attrs []template.Attr) *Elem {
	fake := &template.Element{Tag: c.ForwardTag, Pos: el.Pos, Attrs: attrs}
	e := &Elem{Tag: c.ForwardTag, Pos: el.Pos}
	k.into, k.intoType = "the <"+c.ForwardTag+"> of "+c.Name, c.ForwardType
	k.attributes(fake, e, htmlElements[c.ForwardTag], false)
	k.into, k.intoType = "", ""
	return e
}

// globalEvents are the events only the window or the document has, with their payload kinds; both
// also take every element event.
var globalEvents = map[string]map[string]string{
	"window": {
		"resize": "ResizeEvent", "beforeprint": "DomEvent", "afterprint": "DomEvent", "online": "DomEvent",
		"offline": "DomEvent", "languagechange": "DomEvent", "pageshow": "DomEvent", "pagehide": "DomEvent",
		"visibilitychange": "VisibilityChangeEvent",
	},
	"document": {"visibilitychange": "VisibilityChangeEvent", "fullscreenchange": "DomEvent", "fullscreenerror": "DomEvent"},
}

// globalElement checks <window> and <document>: only on: attributes and no content (OUI0087).
func (k *checker) globalElement(el *template.Element) Item {
	g := &Global{Document: el.Tag == "document"}
	e := &Elem{Tag: el.Tag, Pos: el.Pos}
	for _, n := range el.Children {
		if t, ok := n.(*template.Text); ok && isBlank(t) {
			continue
		}
		k.diagPos("OUI0087", el.Pos, "<%s> takes no content: it is only a place for on: listeners", el.Tag)
		break
	}
	k.global = el.Tag
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if !strings.HasPrefix(a.Name, "on:") {
			k.diagPos("OUI0087", a.Pos, "<%s> takes only on: attributes, not %s", el.Tag, a.Name)
			continue
		}
		k.directive(el, e, a, "")
	}
	k.global = ""
	g.Listen = e.Listen
	return g
}

// paramFold is the parameter whose name equals name except for case, or nil. Attribute names are
// written in lower case, so such a name is a slip and not an attribute to forward.
func (c *Component) paramFold(name string) *Field {
	for _, f := range c.Fields {
		if f.Role == RoleParam && strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return nil
}

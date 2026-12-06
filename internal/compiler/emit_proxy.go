package compiler

import (
	"strconv"
	"strings"
)

// Code for custom elements that have a typed proxy.

// proxyTypeName is the name of the proxy type as the generated file writes it.
func (e *emitter) proxyTypeName(t *Type) string { return t.Name }

// proxyType is the proxy's type name, qualified when it is declared in another package.
func (e *emitter) proxyType(px *Proxy) string {
	if px.Pkg != e.c.Pkg {
		return e.pkgAlias(px.Pkg) + "." + px.Name
	}
	return px.Name
}

// typedProps writes the properties of a typed element set from markup.
func (e *emitter) typedProps(el *Elem, n, sv string) {
	for _, tp := range el.TProps {
		name := strconv.Quote(tp.Prop.JS)
		if tp.Static {
			switch tp.Prop.Kind {
			case PropText:
				e.w("ctx.SetPropertyText(%s, %s, %q)\n", n, name, tp.Text)
			case PropBool:
				e.w("ctx.SetPropertyBool(%s, %s, %v)\n", n, name, tp.Bool)
			case PropNumber:
				e.w("ctx.SetPropertyNumber(%s, %s, %s)\n", n, name, strconv.FormatFloat(tp.Number, 'g', -1, 64))
			}
			continue
		}
		var m string
		var always bool
		var goT, val string
		switch {
		case tp.Parts != nil:
			m, always = e.maskOfParts(tp.Parts)
			goT, val = "string", e.partsString(tp.Parts)
		default:
			m, always = e.maskOf(tp.Expr)
			x := e.expr(tp.Expr)
			switch tp.Prop.Kind {
			case PropText:
				goT, val = "string", x
				if t := tp.Expr.Type; t != nil && (t.Pkg != nil || t.GoSource != "") {
					val = "string(" + x + ")"
				}
			case PropBool:
				goT, val = "bool", x
			case PropNumber:
				goT, val = "float64", "float64("+x+")"
			}
		}
		e.w("rt.Typed(%s, %s, %s, %s, %v, func() %s { return %s })\n", sv, n, name, m, always, goT, val)
	}
}

// proxyRefCall writes the binding of a reference to the element, when it has one.
func (e *emitter) refCall(el *Elem, n, sv string) {
	bind := "rt.Ref"
	if el.Proxy != nil {
		bind = "rt.ProxyRef"
	}
	if el.RefExpr != nil {
		e.w("%s(%s, &%s, %s)\n", bind, sv, e.expr(el.RefExpr), n)
	}
	if el.Ref != nil {
		e.w("%s(%s, &c.%s, %s)\n", bind, sv, el.Ref.Name, n)
	}
}

// proxySetup writes the request for the element's proxy, made once its commit has been applied:
// the reference gets the proxy, and each `on:` handler is subscribed to its Signal.
func (e *emitter) proxySetup(el *Elem, n, sv string) {
	if len(el.Subs) == 0 && el.Ref == nil && el.RefExpr == nil {
		return
	}
	ptype := e.proxyType(el.Proxy)
	ref := "nil"
	switch {
	case el.RefExpr != nil:
		ref = "&" + e.expr(el.RefExpr)
	case el.Ref != nil:
		ref = "&c." + el.Ref.Name
	}
	if len(el.Subs) == 0 {
		e.w("rt.Proxy[%s](%s, %s, %q, %s, nil)\n", ptype, sv, n, el.Tag, ref)
		return
	}
	e.w("rt.Proxy[%s](%s, %s, %q, %s, func(p *%s) {\n", ptype, sv, n, el.Tag, ref, ptype)
	for _, s := range el.Subs {
		arg := "struct{}"
		if s.Event.Arg != nil {
			arg = e.goType(s.Event.Arg)
		}
		field := "&p." + s.Event.Name
		switch {
		case s.Inline != nil && s.Event.Arg != nil:
			e.w("rt.On(%s, %s, func(e %s) {\n", sv, field, arg)
			e.stmts(s.Inline, nil)
			e.w("})\n")
		case s.Inline != nil:
			e.w("rt.On(%s, %s, func(struct{}) {\n", sv, field)
			e.stmts(s.Inline, nil)
			e.w("})\n")
		case s.Arg:
			e.w("rt.On(%s, %s, func(a %s) { c.%s(a) })\n", sv, field, arg, s.Method.Name)
		default:
			e.w("rt.On(%s, %s, func(%s) { c.%s() })\n", sv, field, arg, s.Method.Name)
		}
	}
	e.w("})\n")
}

// htyped is a typed property written into HTML as an attribute, which is how a custom element
// that has not been upgraded yet reads it.
func (e *emitter) htyped(tp *TypedProp) hattr {
	name := strings.ToLower(tp.Prop.JS)
	return hattr{name, func() {
		switch {
		case tp.Static:
			switch tp.Prop.Kind {
			case PropText:
				e.hraw(" " + name + `="` + htmlEscAttr(tp.Text) + `"`)
			case PropBool:
				if tp.Bool {
					e.hraw(" " + name + `=""`)
				}
			case PropNumber:
				e.hraw(" " + name + `="` + strconv.FormatFloat(tp.Number, 'g', -1, 64) + `"`)
			}
		case tp.Parts != nil:
			e.hraw(" " + name + `="`)
			e.hparts(tp.Parts, true)
			e.hraw(`"`)
		case tp.Prop.Kind == PropBool:
			e.hcode("if %s {\n", e.expr(tp.Expr))
			e.hraw(" " + name + `=""`)
			e.hflush()
			e.w("}\n")
		default:
			e.hraw(" " + name + `="`)
			if tp.Prop.Kind == PropNumber {
				e.hcode("h.Attr(rt.Format(%s))\n", e.expr(tp.Expr))
			} else {
				x := e.expr(tp.Expr)
				if t := tp.Expr.Type; t != nil && (t.Pkg != nil || t.GoSource != "") {
					x = "string(" + x + ")"
				}
				e.hcode("h.Attr(%s)\n", x)
			}
			e.hraw(`"`)
		}
	}}
}

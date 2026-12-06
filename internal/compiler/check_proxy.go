package compiler

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui/template"
)

// The checks of a custom element that has a typed proxy (OUI0081 to OUI0084).

// proxyGlobalAttr reports whether an attribute stays a plain attribute on a typed element: the HTML
// global attributes, data-* and aria-*, and the shadow-tree part attributes.
func proxyGlobalAttr(name string) bool {
	return globalAttrs[name] || name == "part" || name == "exportparts" ||
		strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-")
}

// proxyAttr checks one attribute of a typed element: a global attribute stays an attribute, anything
// else is a property of the proxy, set with a typed value.
func (k *checker) proxyAttr(e *Elem, a *template.Attr) {
	if proxyGlobalAttr(a.Name) {
		e.Attrs = append(e.Attrs, k.plainAttr(a))
		return
	}
	pr := k.proxy.prop(a.Name)
	switch {
	case pr == nil:
		k.diagPos("OUI0081", a.Pos, "%s has no property %s; check the spelling (max-items and maxItems both find MaxItems), or add the field to %s (its properties: %s)", k.proxy.Name, a.Name, k.proxy.Name, k.proxy.propList())
		return
	case pr.ReadOnly:
		k.diagPos("OUI0081", a.Pos, "%s.%s is read-only and cannot be set from a template; remove the oneui:\"readonly\" option or the attribute", k.proxy.Name, pr.Name)
		return
	}
	if tp := k.typedValue(a, pr); tp != nil {
		e.TProps = append(e.TProps, tp)
	}
}

// typedValue checks the value of an attribute against the type of the property and returns the
// binding, or nil after reporting OUI0083.
func (k *checker) typedValue(a *template.Attr, pr *ProxyProp) *TypedProp {
	tp := &TypedProp{Prop: pr}
	fail := func(format string, args ...any) *TypedProp {
		k.diagPos("OUI0083", a.Pos, format, args...)
		return nil
	}
	if pr.Kind == PropNone {
		return fail("%s.%s has type %s, which markup cannot set; use a string, bool, number or enum type, or pass the value from Go code", k.proxy.Name, pr.Name, pr.Type)
	}
	hasExpr := false
	for _, p := range a.Value {
		if p.Expr != nil {
			hasExpr = true
		}
	}
	if !hasExpr {
		var sb strings.Builder
		for _, p := range a.Value {
			sb.WriteString(p.Lit)
		}
		text := sb.String()
		tp.Static = true
		switch pr.Kind {
		case PropText:
			if pr.Enum != nil && !contains(pr.Enum, text) {
				return fail("%q is not a value of %s; use one of %s", text, pr.Type, strings.Join(pr.Enum, ", "))
			}
			tp.Text = text
		case PropBool:
			switch text {
			case "", "true":
				tp.Bool = true
			case "false":
			default:
				return fail("%q is not a boolean; write the attribute alone, or true or false", text)
			}
		case PropNumber:
			f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return fail("%q is not a number", text)
			}
			tp.Number = f
		}
		return tp
	}
	if len(a.Value) == 1 {
		x := k.typed(a.Value[0].Expr)
		if x.Node == nil || bad(x.Type) {
			return nil
		}
		ok := false
		switch pr.Kind {
		case PropText:
			ok = x.Type.Kind == KString || x.Type.Kind == KAny
			if ok && pr.Named && x.Type.Kind == KString && !x.Type.Untyped && (x.Type.Pkg != pr.Type.Pkg || x.Type.GoSource != pr.Type.GoSource) {
				ok = false
			}
		case PropBool:
			ok = x.Type.Kind == KBool || x.Type.Kind == KAny
		case PropNumber:
			ok = x.Type.numeric() || x.Type.Kind == KAny
		}
		if !ok {
			return fail("%s.%s takes a %s; the expression is a %s", k.proxy.Name, pr.Name, pr.Type, x.Type)
		}
		tp.Expr = x
		return tp
	}
	// Text mixed with expressions is a string.
	if pr.Kind != PropText || pr.Named {
		return fail("%s.%s is a %s; text and expressions can only be mixed in a string property", k.proxy.Name, pr.Name, pr.Type)
	}
	for _, p := range a.Value {
		if p.Expr == nil {
			tp.Parts = append(tp.Parts, IPart{Lit: p.Lit})
			continue
		}
		x := k.typed(p.Expr)
		k.printable(x, p.Expr)
		tp.Parts = append(tp.Parts, IPart{Expr: x})
	}
	return tp
}

// proxyListener checks on:event for an event of the proxy: the handler is subscribed to the proxy's
// Signal, not to a DOM listener.
func (k *checker) proxyListener(e *Elem, a *template.Attr, ev *ProxyEvent, eventPos template.Pos) {
	if ev.Bad {
		k.diagPos("OUI0082", eventPos, "%s.%s cannot be subscribed to: an event is a field of type oneui.Signal[T] (T a string, bool or number, or struct{} for none)", k.proxy.Name, ev.Name)
		return
	}
	sub := &ProxySub{Event: ev}
	if te := singleExpr(a); te != nil {
		sub.Arg = ev.Arg != nil
		sub.Inline = k.parseStmtsFor(te, ev.Arg != nil, ev.Arg)
		if sub.Inline != nil {
			e.Subs = append(e.Subs, sub)
		}
		return
	}
	if !a.HasValue || len(a.Value) != 1 || a.Value[0].Expr != nil {
		k.diagPos("OUI0021", a.ValuePos, "on:%s needs a method name or {statements}", a.Name[len("on:"):])
		return
	}
	name := strings.TrimSpace(a.Value[0].Lit)
	m, ok := k.comp.Methods[name]
	if !ok {
		k.diagPos("OUI0021", a.ValuePos, "%s has no method %s; declare it, or write a statement in braces: on:%s=\"{count++}\"", k.comp.Name, name, a.Name[len("on:"):])
		return
	}
	sub.Method = m
	switch {
	case m.Results != 0:
		k.diagPos("OUI0022", a.ValuePos, "handler %s must not return a value", name)
		return
	case len(m.Params) == 0:
	case ev.Arg != nil && len(m.Params) == 1 && sameType(m.Params[0].Type, ev.Arg):
		sub.Arg = true
	case ev.Arg == nil:
		k.diagPos("OUI0022", a.ValuePos, "the event %s has no argument, so handler %s must be func()", ev.Name, name)
		return
	default:
		k.diagPos("OUI0022", a.ValuePos, "handler %s must be func() or take the event's argument, a %s", name, ev.Arg)
		return
	}
	e.Subs = append(e.Subs, sub)
}

// sameType reports whether two modelled types name the same Go type, as far as a handler's
// parameter and an event's argument go.
func sameType(a, b *Type) bool {
	return a != nil && b != nil && a.Kind == b.Kind && a.Kind != KInvalid && a.GoSource == b.GoSource && a.Pkg == b.Pkg && a.Ptr == b.Ptr
}

// checkSlots warns about a child whose slot attribute names a slot the proxy does not declare.
func (k *checker) checkSlots(el *template.Element, px *Proxy) {
	for _, n := range el.Children {
		ch, ok := n.(*template.Element)
		if !ok {
			continue
		}
		a, ok := ch.Attr("slot")
		if !ok || !a.HasValue || len(a.Value) != 1 || a.Value[0].Expr != nil {
			continue
		}
		if name := a.Value[0].Lit; !px.hasSlot(name) {
			k.diagPos("OUI0084", a.Pos, "%s declares no slot %q (its slots: %s); fix the name, or add //oneui:slot %s to %s", px.Name, name, strings.Join(px.Slots, ", "), name, px.Name)
		}
	}
}

// refMatches reports whether a field of type t can hold the reference of element e: a ProxyRef of
// its proxy for a typed element, an ElementRef for any other.
func refMatches(e *Elem, t *Type) bool {
	if e.Proxy != nil {
		return t.Kind == KProxyRef && t.Name == e.Proxy.Name
	}
	return t.Kind == KRef
}

// refTypeFor is the field type that binds a reference to element e, for messages.
func refTypeFor(e *Elem) string {
	if e.Proxy != nil {
		return "oneui.ProxyRef[" + e.Proxy.Name + "]"
	}
	return "oneui.ElementRef"
}

func (px *Proxy) propList() string {
	var names []string
	for _, p := range px.Props {
		if !p.ReadOnly {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func (px *Proxy) eventList() string {
	var names []string
	for _, ev := range px.Events {
		n := ev.JS
		if n == "" {
			n = ev.Name
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// exportName turns an event name such as time-changed into the field name TimeChanged.
func exportName(event string) string {
	var b strings.Builder
	up := true
	for _, r := range event {
		if r == '-' || r == '_' {
			up = true
			continue
		}
		if up {
			b.WriteString(strings.ToUpper(string(r)))
			up = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

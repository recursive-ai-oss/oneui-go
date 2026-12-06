package reloadimpl

import (
	"reflect"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/compiler"
	"recursiveai.org/go/oneui/rt"
)

// Typed custom elements in a reloaded template: the same writes and subscriptions the generated
// code makes, by reflection.

// number reads any Go number as the double a script host receives.
func number(v reflect.Value) float64 {
	v = deref(v)
	switch k := v.Kind(); {
	case isInt(k):
		if k >= reflect.Uint && k <= reflect.Uintptr {
			return float64(v.Uint())
		}
		return float64(v.Int())
	case isFloat(k):
		return v.Float()
	}
	return 0
}

// typedProp writes and binds a property of a typed element.
func (in *instance) typedProp(tp *compiler.TypedProp, n oneui.NodeID, s *rt.Scope, e *env) {
	ctx, name := in.ctx, tp.Prop.JS
	if tp.Static {
		switch tp.Prop.Kind {
		case compiler.PropText:
			ctx.SetPropertyText(n, name, tp.Text)
		case compiler.PropBool:
			ctx.SetPropertyBool(n, name, tp.Bool)
		case compiler.PropNumber:
			ctx.SetPropertyNumber(n, name, tp.Number)
		}
		return
	}
	if tp.Parts != nil {
		mask, always := partsMask(tp.Parts)
		rt.Typed(s, n, name, mask, always, func() string { return e.parts(tp.Parts) })
		return
	}
	mask, always := maskOf(tp.Expr)
	switch tp.Prop.Kind {
	case compiler.PropText:
		rt.Typed(s, n, name, mask, always, func() string { return deref(e.expr(tp.Expr)).String() })
	case compiler.PropBool:
		rt.Typed(s, n, name, mask, always, func() bool { return e.boolean(tp.Expr) })
	case compiler.PropNumber:
		rt.Typed(s, n, name, mask, always, func() float64 { return number(e.expr(tp.Expr)) })
	}
}

// proxy binds the reference of a typed element and, once its commit is applied, asks the host for
// its proxy and subscribes the template's handlers to the proxy's signals.
func (in *instance) proxy(el *compiler.Elem, n oneui.NodeID, s *rt.Scope, e *env) {
	ctx := in.ctx
	var ref reflect.Value // *oneui.ProxyRef[T]
	switch {
	case el.Ref != nil:
		ref = in.rv.Elem().FieldByName(el.Ref.Name).Addr()
	case el.RefExpr != nil:
		if v := e.expr(el.RefExpr); v.CanAddr() {
			ref = v.Addr()
		}
	}
	if ref.IsValid() {
		ref.MethodByName("Bind").Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(n)})
	}
	if len(el.Subs) == 0 && !ref.IsValid() {
		return
	}
	ctx.AfterCommit(func() {
		if s.Disposed() {
			return
		}
		host := ctx.ElementProxies()
		if host == nil {
			ctx.ReportMount(n, el.Tag, oneui.ErrNoProxyHost)
			return
		}
		v, err := host.ElementProxy(n, el.Tag)
		if err != nil {
			ctx.ReportMount(n, el.Tag, err)
			return
		}
		pv := reflect.ValueOf(v)
		if ref.IsValid() {
			set := ref.MethodByName("SetProxy")
			if !pv.IsValid() || pv.Kind() != reflect.Pointer || !pv.Type().AssignableTo(set.Type().In(0)) {
				ctx.ReportMount(n, el.Tag, oneui.ErrProxyType)
				return
			}
			set.Call([]reflect.Value{pv})
		}
		if !pv.IsValid() || pv.Kind() != reflect.Pointer || pv.Elem().Kind() != reflect.Struct {
			ctx.ReportMount(n, el.Tag, oneui.ErrProxyType)
			return
		}
		for _, sub := range el.Subs {
			in.subscribe(n, el.Tag, sub, pv, s, e)
		}
	})
}

func (in *instance) subscribe(pn oneui.NodeID, ptag string, sub *compiler.ProxySub, pv reflect.Value, s *rt.Scope, e *env) {
	f := pv.Elem().FieldByName(sub.Event.Name)
	if !f.IsValid() || !f.CanAddr() {
		in.ctx.ReportMount(pn, ptag, oneui.ErrProxyType)
		return
	}
	m := f.Addr().MethodByName("Subscribe")
	if !m.IsValid() {
		in.ctx.ReportMount(pn, ptag, oneui.ErrProxyType)
		return
	}
	fn := reflect.MakeFunc(m.Type().In(0), func(args []reflect.Value) []reflect.Value {
		in.ctx.Batch(func() {
			in.guard(func() {
				h := *e
				if sub.Event.Arg != nil {
					h.evv = args[0]
				}
				if sub.Inline != nil {
					h.run(sub.Inline)
					return
				}
				var margs []reflect.Value
				if sub.Arg {
					margs = append(margs, args[0])
				}
				callValue(methodOf(in.rv, sub.Method.Name), margs)
			})
		})
		return nil
	})
	if unsub, ok := m.Call([]reflect.Value{fn})[0].Interface().(func()); ok {
		s.OnDispose(unsub)
	}
}

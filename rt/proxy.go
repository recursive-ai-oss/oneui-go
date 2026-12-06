package rt

import (
	"fmt"
	"math"

	"recursiveai.org/go/oneui"
)

// Typed properties of custom elements with a proxy: each binding writes its
// first value, then again only when the value differs from the last one
// written. The value's type travels with it (text, boolean or number), so a
// script host sets `false` or `3` rather than the text "false" or "3".

// PropType is the Go types a typed property is written as: a string (an enum
// is converted to one), a boolean and a double.
type PropType interface{ string | bool | float64 }

func setTyped[T PropType](ctx *oneui.Context, n oneui.NodeID, name string, v T) {
	switch x := any(v).(type) {
	case string:
		ctx.SetPropertyText(n, name, x)
	case bool:
		ctx.SetPropertyBool(n, name, x)
	case float64:
		ctx.SetPropertyNumber(n, name, x)
	}
}

// Typed binds the typed property name of n to f.
func Typed[T PropType](s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() T) {
	last := f()
	ctx := s.Ctx
	setTyped(ctx, n, name, last)
	s.add(mask, always, func() {
		// A NaN is never equal to itself; compare it as a number would be sent.
		if v := f(); v != last && !(isNaN(v) && isNaN(last)) {
			last = v
			setTyped(ctx, n, name, v)
		}
	})
}

// TypedPtr is [Typed] for a nullable property: a nil pointer is null.
func TypedPtr[T PropType](s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() *T) {
	ctx := s.Ctx
	write := func(p *T) {
		if p == nil {
			ctx.SetPropertyNull(n, name)
			return
		}
		setTyped(ctx, n, name, *p)
	}
	last := f()
	write(last)
	s.add(mask, always, func() {
		v := f()
		if (v == nil) == (last == nil) && (v == nil || *v == *last || (isNaN(*v) && isNaN(*last))) {
			return
		}
		if v == nil {
			last = nil
		} else {
			c := *v
			last = &c
		}
		write(v)
	})
}

func isNaN[T PropType](v T) bool {
	f, ok := any(v).(float64)
	return ok && math.IsNaN(f)
}

// NumberPtr converts a pointer to any number type to the *float64 [TypedPtr]
// takes, keeping nil.
func NumberPtr[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64](p *T) *float64 {
	if p == nil {
		return nil
	}
	f := float64(*p)
	return &f
}

// TextPtr converts a pointer to a string type to the *string [TypedPtr] takes,
// keeping nil.
func TextPtr[T ~string](p *T) *string {
	if p == nil {
		return nil
	}
	s := string(*p)
	return &s
}

// ProxyRef binds a reference to a typed element to n.
func ProxyRef[T any](s *Scope, r *oneui.ProxyRef[T], n oneui.NodeID) { r.Bind(s.Ctx, n) }

// Proxy asks for the proxy of the element n, whose tag is tag, once the commit
// that created it has been applied, then stores it in ref (when not nil) and
// calls setup to subscribe the template's handlers. A failure is reported with
// [oneui.Context.ReportMount]. Nothing happens when the scope was disposed
// before the commit.
func Proxy[T any](s *Scope, n oneui.NodeID, tag string, ref *oneui.ProxyRef[T], setup func(*T)) {
	ctx := s.Ctx
	ctx.AfterCommit(func() {
		if s.dead {
			return
		}
		p, err := proxyOf[T](ctx, n, tag)
		if err != nil {
			ctx.ReportMount(n, tag, err)
			return
		}
		if ref != nil {
			ref.SetProxy(p)
		}
		if setup != nil {
			setup(p)
		}
	})
}

// proxyOf asks the host for the proxy of n and returns it as *T. It fails with
// [oneui.ErrNoProxyHost], the host's own error, or [oneui.ErrProxyType].
func proxyOf[T any](ctx *oneui.Context, n oneui.NodeID, tag string) (*T, error) {
	host := ctx.ElementProxies()
	if host == nil {
		return nil, oneui.ErrNoProxyHost
	}
	v, err := host.ElementProxy(n, tag)
	if err != nil {
		return nil, err
	}
	p, ok := v.(*T)
	if !ok || p == nil {
		return nil, fmt.Errorf("%w: <%s> gave %T", oneui.ErrProxyType, tag, v)
	}
	return p, nil
}

// On subscribes h to an event of a typed element proxy for the life of the
// scope. Each event is one batch, like a DOM event, so the state changes the
// handler makes become one change set.
func On[A any](s *Scope, sig *oneui.Signal[A], h func(A)) {
	ctx := s.Ctx
	unsub := sig.Subscribe(func(a A) { ctx.Batch(func() { h(a) }) })
	s.cleanups = append(s.cleanups, unsub)
}

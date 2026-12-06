package oneui

import "fmt"

// ElementProxyHost supplies the proxy of a custom element a template uses with
// a typed proxy. A change-set sink that is also a host (the browser backend, a
// native document) is picked up by [New] with no option; otherwise pass
// [WithElementProxies].
//
// The context asks only after the sink has applied the commit that created the
// element, on the context's goroutine, so a host can map the node to the real
// element it made. Subscriptions are made then, and removed when the block that
// owns the element is disposed; a block disposed before its commit was applied
// never asks.
type ElementProxyHost interface {
	// ElementProxy returns the proxy of the element node, whose tag is tag.
	// It returns the same value for the same node, and a pointer to the proxy
	// struct the template names (*PlayerProxy). A host that has no proxy for
	// the element returns an error, which the context reports (see
	// [Context.Mount]).
	ElementProxy(node NodeID, tag string) (any, error)
}

// WithElementProxies sets the host that supplies element proxies, replacing the
// sink's when it is one.
func WithElementProxies(h ElementProxyHost) Option { return func(c *Context) { c.proxies = h } }

// ElementProxies returns the host of element proxies, or nil when there is
// none.
func (c *Context) ElementProxies() ElementProxyHost { return c.proxies }

// Errors of element proxies. Test with errors.Is.
var (
	// ErrNoProxyHost is reported when a mounted template uses a custom element
	// with a typed proxy event or reference and the context has no
	// [ElementProxyHost]. It wraps [ErrInvalidOperation].
	ErrNoProxyHost = fmt.Errorf("%w: a template uses a typed element proxy and the context has no ElementProxyHost", ErrInvalidOperation)
	// ErrProxyType is reported when the host returns a proxy of another type
	// than the template names. It wraps [ErrInvalidOperation].
	ErrProxyType = fmt.Errorf("%w: the element proxy has another type than the template names", ErrInvalidOperation)
)

// ReportMount reports err as a failure of the commit that is running and makes
// the [Context.Mount] that started it return err once the commit is done. The
// component stays mounted, as for any error found after its nodes were applied.
// A nil error is ignored. For generated code, which uses it when an element's
// proxy cannot be had.
func (c *Context) ReportMount(err error) {
	if err == nil {
		return
	}
	if c.proxyErr == nil {
		c.proxyErr = err
	}
	c.report(err)
}

// Proxy asks the host for the proxy of node and returns it as *T. It fails with
// [ErrNoProxyHost], the host's own error, or [ErrProxyType]. For generated
// code; hand-written code reads [ProxyRef.Proxy].
func Proxy[T any](c *Context, node NodeID, tag string) (*T, error) {
	if c.proxies == nil {
		return nil, ErrNoProxyHost
	}
	v, err := c.proxies.ElementProxy(node, tag)
	if err != nil {
		return nil, err
	}
	p, ok := v.(*T)
	if !ok || p == nil {
		return nil, fmt.Errorf("%w: <%s> gave %T", ErrProxyType, tag, v)
	}
	return p, nil
}

// ProxyRef is the reference to an element that has a typed proxy
// (`ref="{Player}"` with a field `Player oneui.ProxyRef[PlayerProxy]`). It holds
// the element's [ElementRef] from the moment the element exists, and its proxy
// once the commit that created the element has been applied.
//
// The zero value is unbound. A ProxyRef must not be copied once it is bound.
type ProxyRef[T any] struct {
	el ElementRef
	p  *T
}

// Bind points the reference at element n of ctx. For generated code, which
// calls it when it builds the element.
func (r *ProxyRef[T]) Bind(ctx *Context, n NodeID) { r.el.Bind(ctx, n) }

// SetProxy stores the element's proxy. For generated code, which calls it once
// the host has given the proxy.
func (r *ProxyRef[T]) SetProxy(p *T) { r.p = p }

// Element returns the plain reference to the element: focus, geometry and
// scrolling. It is never nil, and it is unbound before the element exists and
// after it is removed.
func (r *ProxyRef[T]) Element() *ElementRef { return &r.el }

// IsBound reports whether the element exists and its proxy has been stored.
func (r *ProxyRef[T]) IsBound() bool { return r.p != nil && r.el.IsBound() }

// Proxy returns the element's proxy. It returns [ErrUnbound] until the commit
// that created the element has been applied (read it from OnMounted or later)
// and after the element is removed.
func (r *ProxyRef[T]) Proxy() (*T, error) {
	if r.p == nil || !r.el.IsBound() {
		return nil, ErrUnbound
	}
	return r.p, nil
}

// Signal is an event of a typed element proxy: the proxy struct declares a
// field of this type for each event the element raises, and a template's `on:`
// attribute subscribes to it. The host raises it with [Signal.Raise]; use
// Signal[struct{}] for an event without an argument.
//
// The zero value is ready to use. A Signal belongs to the goroutine of the
// context that subscribes to it; it is not safe for concurrent use.
type Signal[T any] struct {
	subs []signalSub[T]
	next uint64
}

type signalSub[T any] struct {
	id uint64
	fn func(T)
}

// Subscribe calls fn on every Raise until the returned function is called.
// Handlers run in the order they subscribed. The function returned is safe to
// call more than once and from inside a handler.
func (s *Signal[T]) Subscribe(fn func(T)) (unsubscribe func()) {
	s.next++
	id := s.next
	s.subs = append(s.subs, signalSub[T]{id, fn})
	return func() {
		for i, x := range s.subs {
			if x.id == id {
				s.subs = append(s.subs[:i:i], s.subs[i+1:]...)
				return
			}
		}
	}
}

// Raise calls the handlers with v. A handler that subscribes or unsubscribes
// takes effect from the next Raise.
func (s *Signal[T]) Raise(v T) {
	subs := s.subs
	for _, x := range subs {
		x.fn(v)
	}
}

// Fire raises the event with the zero value of T, for events without an
// argument.
func (s *Signal[T]) Fire() {
	var zero T
	s.Raise(zero)
}

// Len returns the number of handlers subscribed.
func (s *Signal[T]) Len() int { return len(s.subs) }

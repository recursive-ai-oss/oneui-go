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

// MountError is what [Context.Mount] and [Context.MountAt] return when the
// component was mounted but a typed custom element in it could not get its
// proxy. Unlike most errors, the call took effect: the component is mounted,
// its nodes are in the document and its other bindings work, so a caller that
// retries gets [ErrInvalidOperation] ("already mounted"), and one that drops
// the component leaks it until [Context.Unmount]. Test with errors.As; errors.Is
// reaches the cause, for example [ErrNoProxyHost] or [ErrProxyType].
type MountError struct {
	Node NodeID // the custom element that failed
	Tag  string // its tag name
	Err  error  // the cause
}

// Error implements error.
func (e *MountError) Error() string {
	return fmt.Sprintf("oneui: <%s> (node %d): %v; the component is mounted", e.Tag, e.Node, e.Err)
}

// Unwrap returns the cause.
func (e *MountError) Unwrap() error { return e.Err }

// ReportMount reports err as the failure of element node, whose tag is tag, in
// the commit that is running, and makes the [Context.Mount] that started it
// return a [*MountError] once the commit is done; the first report wins. A nil
// error is ignored. It is plumbing for generated code and the reload
// interpreter, outside the compatibility promise as package rt is.
func (c *Context) ReportMount(node NodeID, tag string, err error) {
	if err == nil {
		return
	}
	me := &MountError{Node: node, Tag: tag, Err: err}
	if c.proxyErr == nil {
		c.proxyErr = me
	}
	c.report(me)
}

// ProxyRef is the reference to an element that has a typed proxy
// (`ref="{Player}"` with a field `Player oneui.ProxyRef[PlayerProxy]`). It holds
// the element's [ElementRef] from the moment the element exists, and its proxy
// once the commit that created the element has been applied.
//
// The zero value is unbound. A ProxyRef must not be copied once it is bound;
// go vet reports a copy.
type ProxyRef[T any] struct {
	_  noCopy
	el ElementRef
	p  *T
}

// noCopy makes go vet's copylocks check report a copied ProxyRef.
type noCopy struct{}

// Lock is a no-op that marks noCopy for go vet.
func (*noCopy) Lock() {}

// Unlock is a no-op that marks noCopy for go vet.
func (*noCopy) Unlock() {}

// Bind points the reference at element n of ctx. Plumbing for generated code,
// which calls it when it builds the element; outside the compatibility
// promise, as package rt is.
func (r *ProxyRef[T]) Bind(ctx *Context, n NodeID) { r.el.Bind(ctx, n) }

// SetProxy stores the element's proxy. Plumbing for generated code, which calls
// it once the host has given the proxy; outside the compatibility promise, as
// package rt is.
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
// Signal[struct{}] and Raise(struct{}{}) for an event without an argument.
//
// The zero value is ready to use. A Signal belongs to the goroutine of the
// context that subscribes to it; it is not safe for concurrent use.
type Signal[T any] struct {
	subs []*signalSub[T]
}

type signalSub[T any] struct {
	fn   func(T)
	dead bool
}

// Subscribe calls fn on every Raise until the returned function is called.
// Handlers run in the order they subscribed. The function returned is safe to
// call more than once and from inside a handler.
func (s *Signal[T]) Subscribe(fn func(T)) (unsubscribe func()) {
	sub := &signalSub[T]{fn: fn}
	s.subs = append(s.subs, sub)
	return func() {
		if sub.dead {
			return
		}
		sub.dead = true
		for i, x := range s.subs {
			if x == sub {
				s.subs = append(s.subs[:i:i], s.subs[i+1:]...)
				return
			}
		}
	}
}

// Raise calls the handlers with v, in subscription order. A handler that was
// unsubscribed before its turn in this Raise is skipped, so a handler that
// disposes the scope of a later one never sees it run; a handler subscribed
// during the Raise first runs on the next one.
func (s *Signal[T]) Raise(v T) {
	subs := s.subs
	for _, x := range subs {
		if !x.dead {
			x.fn(v)
		}
	}
}

//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"syscall/js"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ErrNoDOM is returned when the page offers nothing to attach to: the container
// is not a DOM node, or the script cannot be installed.
var ErrNoDOM = errors.New("browser: no DOM element to attach to")

// ErrScript is returned when the page has already loaded oneui-browser.js of an
// older release, which this program cannot drive.
var ErrScript = errors.New("browser: the page's oneui-browser.js is from an older release of oneui")

// checkScript reports whether the script the page holds is one this program
// can drive. A newer one is: it keeps what an older program calls.
func checkScript(g js.Value) error {
	v := 0
	if x := g.Get("version"); x.Type() == js.TypeNumber {
		v = x.Int()
	}
	if v < scriptVersion {
		return fmt.Errorf("%w: it has script version %d and this program needs %d; serve the oneui-browser.js of the release the program is built with (see browser.Glue)", ErrScript, v, scriptVersion)
	}
	return nil
}

// Install makes sure the page has the bundled script ([Glue]). When
// globalThis.oneuiBrowser is already defined, for instance by a script tag
// loading oneui-browser.js, it only checks that the script is not older than the
// program ([ErrScript]). Otherwise it evaluates [Glue] with the Function
// constructor, which a content security policy without 'unsafe-eval' refuses;
// the error then says so.
func Install() (err error) {
	if g := js.Global().Get("oneuiBrowser"); g.Truthy() {
		return checkScript(g)
	}
	defer func() {
		// syscall/js reports a JavaScript exception as a panic of type js.Error; here that is the
		// documented way the page says "refused".
		if r := recover(); r != nil {
			err = fmt.Errorf("browser: installing the script failed (load oneui-browser.js with a script tag when the page forbids eval): %v", r)
		}
	}()
	js.Global().Get("Function").New(Glue()).Invoke()
	if !js.Global().Get("oneuiBrowser").Truthy() {
		return errors.New("browser: the script did not define oneuiBrowser")
	}
	return nil
}

// Option configures [New], [Mount] and [Define].
type Option func(*config)

type config struct {
	sched   oneui.Scheduler
	diag    func(error)
	ctxOpts []oneui.Option
}

// WithScheduler sets the scheduler timers use. The default is [Scheduler],
// which runs on the page's timers.
func WithScheduler(s oneui.Scheduler) Option { return func(c *config) { c.sched = s } }

// WithErrorHandler sets the function that receives problems the runtime cannot
// return to a caller: a set the page refused, a malformed event, an event for a
// node with no listener. The default writes them to console.error.
func WithErrorHandler(f func(error)) Option { return func(c *config) { c.diag = f } }

// WithContextOptions passes options to [oneui.New] after the ones this package
// sets, so they win.
func WithContextOptions(opts ...oneui.Option) Option {
	return func(c *config) { c.ctxOpts = append(c.ctxOpts, opts...) }
}

func newConfig(opts []Option) *config {
	c := &config{sched: Scheduler{}}
	for _, o := range opts {
		o(c)
	}
	if c.diag == nil {
		c.diag = func(err error) { js.Global().Get("console").Call("error", err.Error()) }
	}
	return c
}

// Host applies change sets to a container element and reports its events. It
// is a [changeset.Sink] and a [changeset.Queries]: layout and focus questions
// are answered by the browser itself, from the elements it holds.
//
// A Host and the context writing to it belong to the page's single thread;
// see the package documentation.
type Host struct {
	h      js.Value
	cb     js.Func
	disp   changeset.Dispatcher
	diag   func(error)
	buf    []byte
	closed bool

	// canvases holds, for each canvas a program has drawn on, what it keeps
	// with the element (see CanvasElement).
	canvases map[changeset.NodeID]*any
	// reading counts the event callbacks that are running: a file's content
	// cannot arrive while one is.
	reading int
}

var (
	_ changeset.Sink          = (*Host)(nil)
	_ changeset.Queries       = (*Host)(nil)
	_ changeset.ElementStates = (*Host)(nil)
	_ changeset.MediaHost     = (*Host)(nil)
	_ oneui.ElementProxyHost  = (*Host)(nil)
)

// New returns a host for the container element root. The element is node
// [changeset.Root]: top-level components are inserted into it. Children the
// page already put there stay where they are; nodes the host creates are
// appended or inserted relative to nodes it knows. The script is installed
// when the page has not loaded it ([Install]).
func New(root js.Value, opts ...Option) (*Host, error) {
	return newHost(root, newConfig(opts))
}

func newHost(root js.Value, c *config) (*Host, error) {
	if root.Type() != js.TypeObject || root.Get("nodeType").Type() != js.TypeNumber {
		return nil, ErrNoDOM
	}
	if err := Install(); err != nil {
		return nil, err
	}
	h := &Host{diag: c.diag}
	h.cb = js.FuncOf(h.onEvent)
	h.h = js.Global().Get("oneuiBrowser").Get("Host").New(root, h.cb)
	return h, nil
}

// SetDispatcher sets where events go: the context writing to the host. [Mount]
// and [NewContext] do it.
func (h *Host) SetDispatcher(d changeset.Dispatcher) { h.disp = d }

// onEvent is the function the script calls for each DOM event of a listened
// type. It returns bit 1 to stop the browser's propagation and bit 2 to prevent
// the default action, as set by the handlers.
func (h *Host) onEvent(_ js.Value, args []js.Value) any {
	if h.closed || h.disp == nil || len(args) < 2 {
		return 0
	}
	node, ev, err := DecodeEvent([]byte(args[1].String()))
	if err != nil {
		h.diag(err)
		return 0
	}
	before := h.fillTransfer(&ev)
	h.reading++
	h.disp.Dispatch(node, &ev)
	h.reading--
	h.storeTransfer(&ev, before)
	flags := 0
	if ev.PropagationStopped() {
		flags |= 1
	}
	if ev.DefaultPrevented() {
		flags |= 2
	}
	return flags
}

// Apply implements [changeset.Sink]. It encodes cs, makes the DOM calls in one
// crossing and returns an error wrapping [changeset.ErrChangeSet] when the page
// refused a change (an unknown node, an element where text belongs, an invalid
// attribute name). Changes before the refused one stay applied: the producer is
// the oneui runtime, which only writes valid sets, so this is a bug report and
// not a case to recover from.
func (h *Host) Apply(cs changeset.ChangeSet) error {
	if h.closed {
		return &changeset.Error{Sequence: cs.Sequence, Index: -1, Msg: "the host is closed"}
	}
	h.buf = cs.AppendBinary(h.buf[:0])
	dst := h.h.Call("buffer", len(h.buf))
	js.CopyBytesToJS(dst, h.buf)
	msg := h.h.Call("apply", len(h.buf)).String()
	for id := range h.canvases {
		if !h.h.Call("has", int(id)).Bool() {
			delete(h.canvases, id)
		}
	}
	if msg != "" {
		return &changeset.Error{Sequence: cs.Sequence, Index: -1, Msg: msg}
	}
	return nil
}

// Close removes the listeners the host added and releases its callback. The DOM
// the host built stays in the page. Close is safe to call more than once.
func (h *Host) Close() {
	if h.closed {
		return
	}
	h.closed = true
	h.h.Call("dispose")
	h.cb.Release()
}

// JSValue returns the script's host object, whose methods tools may call to read
// the page back (see oneui-browser.js). Its members are not a stable interface.
func (h *Host) JSValue() js.Value { return h.h }

// Node returns the DOM node for id, or the undefined value when the host has no
// such node. It lets code that holds a node id reach the element, for example
// to call a method no change set expresses.
func (h *Host) Node(id changeset.NodeID) js.Value {
	return h.h.Get("nodes").Call("get", int(id))
}

// BoundingClientRect implements [changeset.Queries] with getBoundingClientRect.
func (h *Host) BoundingClientRect(n changeset.NodeID) (changeset.Rect, bool) {
	v := h.h.Call("rect", int(n))
	if v.IsNull() {
		return changeset.Rect{}, false
	}
	return changeset.Rect{X: v.Index(0).Float(), Y: v.Index(1).Float(), W: v.Index(2).Float(), H: v.Index(3).Float()}, true
}

// ViewportSize implements [changeset.Queries]: innerWidth and innerHeight.
func (h *Host) ViewportSize() changeset.Size {
	v := h.h.Call("viewport")
	return changeset.Size{W: v.Index(0).Float(), H: v.Index(1).Float()}
}

// ScrollMetrics implements [changeset.Queries] with the element's scroll and
// client extents.
func (h *Host) ScrollMetrics(n changeset.NodeID) (changeset.ScrollMetrics, bool) {
	v := h.h.Call("metrics", int(n))
	if v.IsNull() {
		return changeset.ScrollMetrics{}, false
	}
	return changeset.ScrollMetrics{ScrollLeft: v.Index(0).Float(), ScrollTop: v.Index(1).Float(),
		ScrollWidth: v.Index(2).Float(), ScrollHeight: v.Index(3).Float(),
		ClientWidth: v.Index(4).Float(), ClientHeight: v.Index(5).Float()}, true
}

// TabbableNodes implements [changeset.Queries]: the elements Tab reaches inside
// root in sequential focus order (positive tabindex ascending, then tree
// order), skipping disabled, inert and undisplayed ones.
func (h *Host) TabbableNodes(root changeset.NodeID) []changeset.NodeID {
	v := h.h.Call("tabbable", int(root))
	out := make([]changeset.NodeID, v.Length())
	for i := range out {
		out[i] = changeset.NodeID(v.Index(i).Int())
	}
	return out
}

// ActiveElement implements [changeset.Queries]: document.activeElement when it
// is one of the host's nodes, otherwise 0.
func (h *Host) ActiveElement() changeset.NodeID {
	return changeset.NodeID(h.h.Call("active").Int())
}

// Contains implements [changeset.Queries] with Node.contains.
func (h *Host) Contains(ancestor, n changeset.NodeID) bool {
	return h.h.Call("contains", int(ancestor), int(n)).Bool()
}

// IsInert implements [changeset.Queries]: n or an ancestor has the inert
// attribute.
func (h *Host) IsInert(n changeset.NodeID) bool { return h.h.Call("inert", int(n)).Bool() }

// NewContext returns a context writing to a new [Host] on root, with the
// browser scheduler. Mount components with [oneui.Context.Mount]. Call
// Host.Close when the page no longer needs it.
func NewContext(root js.Value, opts ...Option) (*oneui.Context, *Host, error) {
	c := newConfig(opts)
	h, err := newHost(root, c)
	if err != nil {
		return nil, nil, err
	}
	ctxOpts := append([]oneui.Option{oneui.WithScheduler(c.sched), oneui.WithErrorHandler(c.diag)}, c.ctxOpts...)
	ctx := oneui.New(h, ctxOpts...) // connects h to the context's event dispatch
	return ctx, h, nil
}

// App is a component running in a page: its context, host and the component.
// Mount returns it with every field set; the zero App is not valid.
type App struct {
	// Context is the runtime the component is mounted in.
	Context *oneui.Context
	// Host is the DOM sink under it.
	Host *Host
	// Component is the mounted component.
	Component oneui.Component
}

// Mount mounts comp into the container element root and returns the running
// app. The component's nodes are inserted after the container's existing
// children. The first set is applied before Mount returns.
func Mount(root js.Value, comp oneui.Component, opts ...Option) (*App, error) {
	ctx, h, err := NewContext(root, opts...)
	if err != nil {
		return nil, err
	}
	if err := ctx.Mount(comp); err != nil {
		h.Close()
		return nil, err
	}
	return &App{Context: ctx, Host: h, Component: comp}, nil
}

// Unmount unmounts the component, which removes its nodes, and closes the host.
// It is safe to call more than once.
func (a *App) Unmount() {
	if a.Host == nil || a.Host.closed {
		return
	}
	_ = a.Context.Unmount(a.Component)
	a.Host.Close()
}

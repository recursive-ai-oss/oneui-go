package oneui

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/internal/domevents"
)

// NodeID names a node of the document. It is [changeset.NodeID]. The zero
// value names no node; as a "before" argument it means [Append].
type NodeID = changeset.NodeID

// Append is the "before" argument that places a node after its parent's last
// child.
const Append NodeID = 0

// Root is the container the sink owns; top-level components are inserted
// into it.
const Root = changeset.Root

// WindowNode and DocumentNode name the page's window and document in
// [Context.AddListener]; see [changeset.WindowNode]. A listener on either stays
// until [Listener.Remove]: no node removal ends it.
const (
	WindowNode   = changeset.WindowNode
	DocumentNode = changeset.DocumentNode
)

// Event is a DOM event reported by the sink. It is [changeset.Event].
type Event = changeset.Event

// Handler handles an event. It runs on the context's goroutine inside a batch,
// so the state changes it makes become one change set.
type Handler func(*Event)

// Errors. Test with errors.Is.
var (
	// ErrInvalidOperation is wrapped by every error for a call made at the
	// wrong time or in the wrong place: a query inside a binding or while a
	// sink applies a set, a timer with no scheduler, a reference that is
	// not bound.
	ErrInvalidOperation = errors.New("oneui: invalid operation")
	// ErrInvalidArgument is wrapped by every error for a value the caller
	// passed that the call cannot accept: a tag that is not a valid custom
	// element name, a nil factory, a tag already defined or not defined (see
	// [Registry]).
	ErrInvalidArgument = errors.New("oneui: invalid argument")
	// ErrNoQueries is returned by a layout or focus query when neither the
	// sink nor the context supplies [changeset.Queries]. It wraps
	// [ErrInvalidOperation].
	ErrNoQueries = fmt.Errorf("%w: the document answers no queries", ErrInvalidOperation)
	// ErrNoScheduler is returned by a timer call on a context with no
	// scheduler. It wraps [ErrInvalidOperation].
	ErrNoScheduler = fmt.Errorf("%w: the context has no scheduler", ErrInvalidOperation)
	// ErrUnbound is returned by an [ElementRef] method called before the element is
	// created or after it is removed. It wraps [ErrInvalidOperation].
	ErrUnbound = fmt.Errorf("%w: the element reference is not bound", ErrInvalidOperation)
	// ErrReentrant is returned by a query or [Context.Commit] made from
	// inside a component's Build or Update or while a sink is applying a
	// set. It wraps [ErrInvalidOperation].
	ErrReentrant = fmt.Errorf("%w: not allowed while building, updating or applying", ErrInvalidOperation)
)

// maxFlushRounds bounds the update rounds of one commit: an Update that
// invalidates state again forever is reported and cut off here.
const maxFlushRounds = 1000

// Scheduler runs callbacks later on the context's goroutine. Schedule arranges
// fn to run once after delay and returns the [Timer] that cancels it (Stop is
// safe to call more than once, and after fn ran). The host chooses the clock:
// a [Loop] for real time, a [ManualScheduler] for tests.
type Scheduler interface {
	Schedule(delay time.Duration, fn func()) *Timer
}

// Option configures [New].
type Option func(*Context)

// WithScheduler sets the scheduler timers use.
func WithScheduler(s Scheduler) Option { return func(c *Context) { c.sched = s } }

// WithQueries sets where layout and focus queries are answered. By default
// they go to the sink, when it implements [changeset.Queries].
func WithQueries(q changeset.Queries) Option { return func(c *Context) { c.queries = q } }

// WithErrorHandler sets a function that receives problems the context cannot
// return to a caller: a sink refusing a set, an event for a node with no
// listener, an Update that never settles. The default drops them (see
// [Context.Err]). The function runs on the context's goroutine.
func WithErrorHandler(f func(error)) Option { return func(c *Context) { c.diag = f } }

// SourceLocation says where an element was written in its template. Programs
// built with the oneui_reload tag record it for template reload and tooling.
type SourceLocation struct {
	File string
	Line int
	Col  int
}

type listener struct {
	id   uint64
	typ  string
	h    Handler
	node NodeID
	gone bool // removed by its owner, and kept until the next set is sent
}

// Listener identifies one handler added with [Context.AddListener].
type Listener struct {
	ctx  *Context
	id   uint64
	node NodeID
}

// Context owns the document connection of one component tree: it allocates
// node ids, records the changes components make, batches them into change
// sets for the sink, routes the sink's events back to handlers, runs timers
// and answers layout queries.
//
// A Context and everything attached to it belong to one goroutine (the UI
// goroutine). To call in from others, use [Loop.Post] or a host's equivalent.
//
// # Methods by audience
//
// Writing the document, for components and tools: CreateElement,
// CreateElementNS, CreateText, Insert, Move, Remove, SetAttribute,
// RemoveAttribute, SetText, SetClass, SetStyle, RemoveStyle, SetProperty,
// AddStyleSheet, Focus, ScrollIntoView, ScrollTo, ScrollBy and AddListener.
// The properties of a typed custom element are SetPropertyText,
// SetPropertyBool, SetPropertyNumber and SetPropertyNull; SetProperty is for
// the text of "value" and "checked".
//
// Running the application: Mount, MountAt, Unmount, Batch, Commit,
// AfterCommit, SetTimeout, SetInterval, SetScheduler, SetQueries, Err and
// Dispatch (called by the sink).
//
// Asking the document: Rect, ViewportSize, ScrollMetrics, Tabbable,
// FocusFirstTabbable, ActiveElement, Contains and IsInert. Each commits first
// and fails with [ErrNoQueries] when the sink answers no queries.
//
// For generated code and tooling only: Report, NoteSource and Source.
type Context struct {
	sink    changeset.Sink
	queries changeset.Queries
	sched   Scheduler
	diag    func(error)

	next    NodeID
	seq     uint64
	pending []changeset.Change
	buf     []changeset.Change

	depth     int
	updating  bool
	applying  bool
	flushing  bool
	dirty     []*Base
	after     []func()
	inbox     []inboxEvent
	err       error
	nodes     nodeTable
	listeners map[NodeID][]listener
	nextL     uint64
	sources   map[NodeID]SourceLocation
	noQueries bool
	sheets    map[string]struct{}
	proxies   ElementProxyHost
	media     changeset.MediaHost

	// Blur and focusout listeners outlive their node's removal, or their own,
	// until the set that removes the node has been applied and the events the
	// sink raised meanwhile are delivered: the focused element of a removed
	// subtree still hears that it lost focus. leaving are the handlers removed
	// from live nodes since the last send, departed those of removed nodes not
	// yet sent, releasing those of the sets applied and not yet released.
	leaving    []Listener
	departed   map[NodeID][]listener
	releasing  []map[NodeID][]listener
	delivering int   // flushes delivering the events of a set
	need       int   // the highest version a pending change needs
	proxyErr   error // the first proxy failure of the commit that is running
}

type inboxEvent struct {
	node NodeID
	ev   *Event
}

// New returns a context that writes to sink. The first node it allocates has
// id 2; [Root] is the sink's.
//
// When the sink can be told where its events go (it has a
// SetDispatcher(changeset.Dispatcher) method, as the reference document and
// the browser host do), New connects the new context to it, so events the
// sink raises reach the components' handlers.
func New(sink changeset.Sink, opts ...Option) *Context {
	c := &Context{sink: sink, next: changeset.FirstID, listeners: map[NodeID][]listener{}}
	for _, o := range opts {
		o(c)
	}
	if c.queries == nil {
		if q, ok := sink.(changeset.Queries); ok {
			c.queries = q
		}
	}
	if c.media == nil {
		if h, ok := sink.(changeset.MediaHost); ok {
			c.media = h
		}
	}
	if c.proxies == nil {
		if h, ok := sink.(ElementProxyHost); ok {
			c.proxies = h
		}
	}
	if d, ok := sink.(interface{ SetDispatcher(changeset.Dispatcher) }); ok {
		d.SetDispatcher(c)
	}
	return c
}

// Err returns the first error the sink returned since the last call to Err
// and clears it. Errors also go to the error handler when set.
func (c *Context) Err() error {
	e := c.err
	c.err = nil
	return e
}

// Report sends a problem to the error handler and remembers it for
// [Context.Err] (the first one is kept). For generated code, which uses it for
// errors it cannot return to a caller. A nil error is ignored.
func (c *Context) Report(err error) { c.report(err) }

func (c *Context) report(err error) {
	if err == nil {
		return
	}
	if c.err == nil {
		c.err = err
	}
	if c.diag != nil {
		c.diag(err)
	}
}

// SetScheduler sets the scheduler timers use. Timers already running keep the
// scheduler they started with.
func (c *Context) SetScheduler(s Scheduler) { c.sched = s }

// SetQueries sets where queries are answered; nil removes them, even the
// sink's.
func (c *Context) SetQueries(q changeset.Queries) { c.queries = q; c.noQueries = q == nil }

func (c *Context) hasQueries() bool { return c.queries != nil && !c.noQueries }

// ---- recording ---------------------------------------------------------------

func (c *Context) record(ch changeset.Change) {
	if v := ch.MinVersion(); v > c.need {
		c.need = v
	}
	if n := len(c.pending); n == cap(c.pending) {
		// Double from a useful size: a long mount (a thousand rows) otherwise
		// regrows the buffer in small steps and copies it each time.
		grown := make([]changeset.Change, n, max(256, 2*n))
		copy(grown, c.pending)
		c.pending = grown
	}
	c.pending = append(c.pending, ch)
	if c.depth == 0 && !c.flushing {
		c.flush()
	}
}

func (c *Context) alloc() NodeID {
	id := c.next
	c.next++
	return id
}

// CreateElement creates a detached HTML element with the lower-case tag.
func (c *Context) CreateElement(tag string) NodeID {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateElement, Node: id, Name: tag})
	return id
}

// CreateElementNS creates a detached element in a namespace, for SVG
// ([changeset.SVGNamespace]); name keeps its case ("linearGradient").
func (c *Context) CreateElementNS(ns, name string) NodeID {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateElementNS, Node: id, Name: name, Value: ns})
	return id
}

// CreateText creates a detached text node.
func (c *Context) CreateText(text string) NodeID {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateText, Node: id, Value: text})
	return id
}

// Insert puts the detached child into parent before the sibling before, or at
// the end when before is 0.
func (c *Context) Insert(parent, child, before NodeID) {
	c.nodes.link(parent, child, before)
	c.record(changeset.Change{Kind: changeset.Insert, Node: parent, Other: child, Before: before})
}

// Move repositions a node already in the tree (identity and listeners kept).
func (c *Context) Move(parent, child, before NodeID) {
	c.nodes.link(parent, child, before)
	c.record(changeset.Change{Kind: changeset.Move, Node: parent, Other: child, Before: before})
}

// Remove destroys the node's subtree and its listeners. Removing a node that
// is already gone does nothing.
func (c *Context) Remove(n NodeID) {
	if !c.nodes.alive(n) {
		return
	}
	c.nodes.kill(n, func(id NodeID) {
		if ls := focusLost(c.listeners[id]); ls != nil {
			if c.departed == nil {
				c.departed = map[NodeID][]listener{}
			}
			c.departed[id] = ls
		}
		delete(c.listeners, id)
		delete(c.sources, id)
	})
	c.record(changeset.Change{Kind: changeset.Remove, Node: n})
}

// SetAttribute sets an attribute. Name "class" replaces the class list.
func (c *Context) SetAttribute(n NodeID, name, value string) {
	c.record(changeset.Change{Kind: changeset.SetAttribute, Node: n, Name: name, Value: value})
}

// RemoveAttribute removes an attribute.
func (c *Context) RemoveAttribute(n NodeID, name string) {
	c.record(changeset.Change{Kind: changeset.RemoveAttribute, Node: n, Name: name})
}

// SetText sets the data of a text node.
func (c *Context) SetText(n NodeID, text string) {
	c.record(changeset.Change{Kind: changeset.SetText, Node: n, Value: text})
}

// SetClass adds the class when on is true and removes it otherwise.
func (c *Context) SetClass(n NodeID, class string, on bool) {
	k := changeset.RemoveClass
	if on {
		k = changeset.AddClass
	}
	c.record(changeset.Change{Kind: k, Node: n, Name: class})
}

// SetStyle sets one inline style property (or a --custom property).
func (c *Context) SetStyle(n NodeID, property, value string) {
	c.record(changeset.Change{Kind: changeset.SetStyle, Node: n, Name: property, Value: value})
}

// RemoveStyle removes one inline style property.
func (c *Context) RemoveStyle(n NodeID, property string) {
	c.record(changeset.Change{Kind: changeset.RemoveStyle, Node: n, Name: property})
}

// SetProperty sets a DOM property from its text form: the form properties
// "value" and "checked" ("checked" takes "true" or "false"), which a sink treats
// by name. A property of a custom element that has a type uses the typed
// setters instead ([Context.SetPropertyText], [Context.SetPropertyBool],
// [Context.SetPropertyNumber], [Context.SetPropertyNull]), which tell a script
// host to set a string, a boolean, a number or null.
func (c *Context) SetProperty(n NodeID, name, value string) {
	c.record(changeset.Change{Kind: changeset.SetProperty, Node: n, Name: name, Value: value})
}

// SetPropertyNull sets a property of a custom element to null. The change set
// that carries it has protocol version 4 ([changeset.VersionTyped]).
func (c *Context) SetPropertyNull(n NodeID, name string) {
	c.record(changeset.NewSetPropertyNull(n, name))
}

// SetPropertyText sets a property of a custom element to a string, which a
// script host sets as a string (version 4). For a native sink it is the same as
// [Context.SetProperty]; for a script host, a string rather than an
// untyped text.
func (c *Context) SetPropertyText(n NodeID, name, value string) {
	c.record(changeset.NewSetPropertyText(n, name, value))
}

// SetPropertyBool sets a property of a custom element to a boolean (version 4).
func (c *Context) SetPropertyBool(n NodeID, name string, value bool) {
	c.record(changeset.NewSetPropertyBool(n, name, value))
}

// SetPropertyNumber sets a property of a custom element to a number (version
// 4). The caller converts to float64; every JavaScript number is a double, so
// integers above 2^53 lose precision.
func (c *Context) SetPropertyNumber(n NodeID, name string, value float64) {
	c.record(changeset.NewSetPropertyNumber(n, name, value))
}

// AddStyleSheet adds a style sheet to the document once per key (a second call
// with the same key does nothing); css is the text for the whole document.
func (c *Context) AddStyleSheet(key, css string) {
	if _, dup := c.sheets[key]; dup {
		return
	}
	if c.sheets == nil {
		c.sheets = map[string]struct{}{}
	}
	c.sheets[key] = struct{}{}
	c.record(changeset.Change{Kind: changeset.AddStyleSheet, Name: key, Value: css})
}

// Focus asks the document to focus the node once the set is applied. Nothing
// happens when it is not a focusable area.
func (c *Context) Focus(n NodeID) { c.record(changeset.Change{Kind: changeset.Focus, Node: n}) }

// ScrollAlign is a scroll alignment: ScrollAlignStart, ScrollAlignCenter, ScrollAlignEnd or
// ScrollAlignNearest.
type ScrollAlign string

// The scroll alignments of CSSOM View's ScrollIntoViewOptions.
const (
	ScrollAlignStart   ScrollAlign = "start"
	ScrollAlignCenter  ScrollAlign = "center"
	ScrollAlignEnd     ScrollAlign = "end"
	ScrollAlignNearest ScrollAlign = "nearest"
)

// Behavior is a scroll behavior: [BehaviorAuto], [BehaviorInstant] or
// [BehaviorSmooth].
type Behavior = changeset.ScrollBehavior

// The scroll behaviors.
const (
	BehaviorAuto    = changeset.BehaviorAuto
	BehaviorInstant = changeset.BehaviorInstant
	BehaviorSmooth  = changeset.BehaviorSmooth
)

// ScrollIntoView is element.scrollIntoView({block, inline, behavior}). The DOM
// default is block start and inline nearest.
func (c *Context) ScrollIntoView(n NodeID, block, inline ScrollAlign, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollIntoView, Node: n, Name: string(block), Value: string(inline), Other: NodeID(b)})
}

func fmtPx(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// ScrollTo is element.scrollTo({left, top, behavior}); a nil axis stays where
// it is.
func (c *Context) ScrollTo(n NodeID, left, top *float64, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollTo, Node: n, Name: fmtPx(left), Value: fmtPx(top), Other: NodeID(b)})
}

// ScrollBy is element.scrollBy({left: dx, top: dy, behavior}).
func (c *Context) ScrollBy(n NodeID, dx, dy float64, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollBy, Node: n, Name: fmtPx(&dx), Value: fmtPx(&dy), Other: NodeID(b)})
}

// NoteSource records where a node was written in its template. For generated
// code (in programs built with the oneui_reload tag) and tooling.
func (c *Context) NoteSource(n NodeID, loc SourceLocation) {
	if c.sources == nil {
		c.sources = map[NodeID]SourceLocation{}
	}
	c.sources[n] = loc
}

// Source returns the location recorded with [Context.NoteSource] for a node,
// if any. For tooling.
func (c *Context) Source(n NodeID) (SourceLocation, bool) {
	l, ok := c.sources[n]
	return l, ok
}

// ---- listeners ---------------------------------------------------------------

// AddListener reports events of DOM type typ on n to h. Handlers on one node
// and type run in the order they were added. The sink is told once per node
// and type, when the first handler is added.
//
// The focused element of a removed subtree still receives blur and focusout, so
// such a handler may run after its component is disposed.
//
// n may be [WindowNode] or [DocumentNode]. No node removal ends such a listener:
// keep the returned [Listener] and call Remove when the component is disposed
// ([Disposer]).
func (c *Context) AddListener(n NodeID, typ string, h Handler) Listener {
	c.nextL++
	l := listener{id: c.nextL, typ: typ, h: h, node: n}
	first := true
	for _, x := range c.listeners[n] {
		if x.typ == typ {
			first = false
			break
		}
	}
	c.listeners[n] = append(c.listeners[n], l)
	if first {
		c.record(changeset.Change{Kind: changeset.AddListener, Node: n, Name: typ})
	}
	return Listener{c, l.id, n}
}

// Remove detaches the handler. The sink is told when it was the last one for
// its node and type. A handler whose node was removed is already gone; this
// does nothing for it.
func (l Listener) Remove() {
	c := l.ctx
	if c == nil {
		return
	}
	for i, x := range c.listeners[l.node] {
		if x.id == l.id && isFocusLoss(x.typ) && l.node < changeset.DocumentNode {
			// Whether the node is being removed with its handler is known
			// when the set is sent.
			if !x.gone {
				c.listeners[l.node][i].gone = true
				c.leaving = append(c.leaving, l)
			}
			return
		}
	}
	l.remove()
}

func (l Listener) remove() {
	c := l.ctx
	n := l.node
	ls := c.listeners[n]
	for i, x := range ls {
		if x.id != l.id {
			continue
		}
		rest := append(ls[:i:i], ls[i+1:]...)
		if len(rest) == 0 {
			delete(c.listeners, n)
		} else {
			c.listeners[n] = rest
		}
		for _, y := range rest {
			if y.typ == x.typ {
				return
			}
		}
		c.record(changeset.Change{Kind: changeset.RemoveListener, Node: n, Name: x.typ})
		return
	}
}

// Dispatch delivers an event from the sink to the handlers of node n and type
// ev.Type, as one batch: the state changes the handlers make are committed
// together. The sink calls it for each node on the event's path that has a
// listener, stopping when the event's propagation is stopped. An event for a
// node with no handler of that type is dropped and reported to the
// error handler.
//
// Dispatch implements [changeset.Dispatcher]. An event that arrives while the
// sink is applying a set is queued and delivered when the set has been
// applied, so a sink is never re-entered.
func (c *Context) Dispatch(n NodeID, ev *Event) {
	if c.applying {
		c.inbox = append(c.inbox, inboxEvent{n, ev})
		return
	}
	var hs []Handler
	for _, l := range c.listeners[n] {
		if l.typ == ev.Type && !l.gone {
			hs = append(hs, l.h)
		}
	}
	if len(hs) == 0 && isFocusLoss(ev.Type) {
		hs = c.removedHandlers(n, ev.Type)
	}
	if len(hs) == 0 {
		c.report(fmt.Errorf("oneui: event %q for node %d, which has no listener of that type", ev.Type, n))
		return
	}
	mouseDefaults(ev)
	ev.CurrentTarget = n
	c.Batch(func() {
		for _, h := range hs {
			h(ev)
		}
	})
}

// ---- batching and commit -------------------------------------------------------

// Batch runs fn with commits deferred: state changes and recorded changes made
// inside it are applied once, as one change set, when the outermost batch
// ends. Batches nest. If fn panics the panic propagates and the recorded
// changes wait for the next commit.
func (c *Context) Batch(fn func()) {
	c.beginBatch()
	ok := false
	defer func() {
		if ok {
			c.endBatch()
		} else if c.depth > 0 {
			c.depth--
		}
	}()
	fn()
	ok = true
}

func (c *Context) beginBatch() { c.depth++ }

// endBatch ends a batch. When it is the outermost, dirty bindings run and the
// result is committed.
func (c *Context) endBatch() {
	if c.depth == 0 {
		return
	}
	c.depth--
	if c.depth == 0 {
		c.flush()
	}
}

// AfterCommit runs fn once, after the next commit has been applied (even when
// the commit is empty). Lifecycle callbacks such as OnMounted use it.
func (c *Context) AfterCommit(fn func()) { c.after = append(c.after, fn) }

// Commit applies what has been recorded now, running dirty bindings first,
// even inside a batch. Queries call it, like a forced synchronous layout. It
// returns the sink's error, if any, and [ErrReentrant] from inside Build or
// Update or while the sink applies.
func (c *Context) Commit() error {
	if c.updating || c.applying {
		return ErrReentrant
	}
	if c.flushing {
		// Called from an after-commit callback: apply what is pending now.
		c.runDirty()
		c.send()
		return c.Err()
	}
	c.flush()
	return c.Err()
}

func (c *Context) invalidate(b *Base) {
	if b.queued {
		return
	}
	b.queued = true
	c.dirty = append(c.dirty, b)
	if c.depth == 0 && !c.flushing {
		c.flush()
	}
}

// flush runs dirty bindings until none is left, sends the change set, runs
// after-commit callbacks and delivers events the sink raised meanwhile.
func (c *Context) flush() {
	if c.flushing {
		return
	}
	c.flushing = true
	defer func() { c.flushing = false }()
	for round := 0; ; round++ {
		c.runDirty()
		c.send()
		afters := c.after
		c.after = nil
		for _, f := range afters {
			f()
		}
		inbox := c.inbox
		c.inbox = nil
		c.flushing = false
		c.delivering++
		for _, e := range inbox {
			c.Dispatch(e.node, e.ev)
		}
		// A handler run here may commit, which flushes again inside this
		// loop: the listeners of removed nodes go when the outermost
		// delivery ends.
		if c.delivering--; c.delivering == 0 {
			c.releasing = nil
		}
		c.flushing = true
		if len(c.dirty) == 0 && len(c.pending) == 0 && len(c.after) == 0 && len(c.inbox) == 0 {
			return
		}
		if round >= maxFlushRounds {
			c.report(fmt.Errorf("oneui: updates did not settle after %d rounds", maxFlushRounds))
			c.dirty, c.pending, c.after, c.inbox = nil, nil, nil, nil
			return
		}
	}
}

func (c *Context) runDirty() {
	c.updating = true
	defer func() { c.updating = false }()
	for rounds := 0; len(c.dirty) > 0; rounds++ {
		if rounds >= maxFlushRounds {
			c.report(fmt.Errorf("oneui: updates did not settle after %d rounds", maxFlushRounds))
			for _, b := range c.dirty {
				b.queued, b.dirty = false, 0
			}
			c.dirty = nil
			return
		}
		list := c.dirty
		c.dirty = nil
		for _, b := range list {
			mask := b.dirty
			b.dirty, b.queued = 0, false
			if b.ctx == c && b.self != nil && b.mounted {
				b.self.Update(mask)
			}
		}
	}
}

func (c *Context) send() {
	for _, l := range c.leaving {
		if c.nodes.alive(l.node) {
			l.remove()
		}
	}
	c.leaving = c.leaving[:0]
	if c.departed != nil {
		c.releasing = append(c.releasing, c.departed)
		c.departed = nil
	}
	if len(c.pending) == 0 {
		return
	}
	c.seq++
	// Swap the two buffers instead of copying: the sink may not keep the
	// slice after Apply, and changes recorded during Apply go to the other one.
	c.buf, c.pending = c.pending, c.buf[:0]
	c.applying = true
	// A set is stamped with the lowest version that can express it, so a sink
	// keeps working until something newer than it implements is used.
	version := max(1, c.need)
	c.need = 0
	err := c.sink.Apply(changeset.ChangeSet{Version: version, Sequence: c.seq, Changes: c.buf})
	c.applying = false
	c.report(err)
}

// ---- timers ------------------------------------------------------------------

// Timer is a pending timeout or interval, or the handle a [Scheduler] returns
// for one callback. Like [time.Timer] it is used from one goroutine, except
// the timers a [Loop] returns, whose Stop is safe from any goroutine. The zero
// Timer is stopped.
type Timer struct {
	stop    func() bool
	stopped bool
}

// NewTimer returns a timer for a [Scheduler] to hand back: stop cancels the
// callback and reports whether it was still pending.
func NewTimer(stop func() bool) *Timer { return &Timer{stop: stop} }

// Stop cancels the timer and reports whether this call stopped it: false when
// it already fired (a timeout) or was already stopped. It is safe to call more
// than once and from inside the timer's own callback; a nil Timer reports
// false.
func (t *Timer) Stop() bool {
	if t == nil || t.stopped {
		return false
	}
	t.stopped = true
	if t.stop == nil {
		return false
	}
	return t.stop()
}

// SetTimeout runs fn once after d, as one batch (like an event handler). It
// returns [ErrNoScheduler] when the context has no scheduler.
func (c *Context) SetTimeout(d time.Duration, fn func()) (*Timer, error) {
	if c.sched == nil {
		return nil, ErrNoScheduler
	}
	t := &Timer{}
	inner := c.sched.Schedule(d, func() {
		if t.stopped {
			return
		}
		t.stopped = true
		c.Batch(fn)
	})
	t.stop = inner.Stop
	return t, nil
}

// SetInterval runs fn every d, as one batch each time. An interval is
// re-armed when it fires, so a slow callback never queues extra runs. It
// returns [ErrNoScheduler] when the context has no scheduler.
func (c *Context) SetInterval(d time.Duration, fn func()) (*Timer, error) {
	if c.sched == nil {
		return nil, ErrNoScheduler
	}
	t := &Timer{}
	var arm func()
	arm = func() {
		inner := c.sched.Schedule(d, func() {
			if t.stopped {
				return
			}
			arm()
			c.Batch(fn)
		})
		t.stop = inner.Stop
	}
	arm()
	return t, nil
}

// ---- queries -------------------------------------------------------------------

func (c *Context) ask() (changeset.Queries, error) {
	if !c.hasQueries() {
		return nil, ErrNoQueries
	}
	if err := c.Commit(); err != nil {
		return nil, err
	}
	return c.queries, nil
}

// Rect returns the node's border box in viewport coordinates (CSS px); ok is
// false for an element with no box. Like every query it commits first.
func (c *Context) Rect(n NodeID) (r changeset.Rect, ok bool, err error) {
	q, err := c.ask()
	if err != nil {
		return r, false, err
	}
	r, ok = q.BoundingClientRect(n)
	return r, ok, nil
}

// ViewportSize returns innerWidth and innerHeight.
func (c *Context) ViewportSize() (changeset.Size, error) {
	q, err := c.ask()
	if err != nil {
		return changeset.Size{}, err
	}
	return q.ViewportSize(), nil
}

// ScrollMetrics returns the node's scroll offsets and extents; ok is false
// when it has none.
func (c *Context) ScrollMetrics(n NodeID) (m changeset.ScrollMetrics, ok bool, err error) {
	q, err := c.ask()
	if err != nil {
		return m, false, err
	}
	m, ok = q.ScrollMetrics(n)
	return m, ok, nil
}

// Tabbable lists the elements inside root that Tab reaches, in sequential
// focus order.
func (c *Context) Tabbable(root NodeID) ([]NodeID, error) {
	q, err := c.ask()
	if err != nil {
		return nil, err
	}
	return q.TabbableNodes(root), nil
}

// FocusFirstTabbable records a Focus for the first tabbable element inside
// root and reports whether there was one.
func (c *Context) FocusFirstTabbable(root NodeID) (bool, error) {
	ns, err := c.Tabbable(root)
	if err != nil || len(ns) == 0 {
		return false, err
	}
	c.Focus(ns[0])
	return true, nil
}

// ActiveElement returns document.activeElement, or 0 for none.
func (c *Context) ActiveElement() (NodeID, error) {
	q, err := c.ask()
	if err != nil {
		return 0, err
	}
	return q.ActiveElement(), nil
}

// Contains is Node.contains (inclusive).
func (c *Context) Contains(ancestor, n NodeID) (bool, error) {
	q, err := c.ask()
	if err != nil {
		return false, err
	}
	return q.Contains(ancestor, n), nil
}

// IsInert reports whether the node or an ancestor has the inert attribute.
func (c *Context) IsInert(n NodeID) (bool, error) {
	q, err := c.ask()
	if err != nil {
		return false, err
	}
	return q.IsInert(n), nil
}

func isFocusLoss(typ string) bool { return typ == "blur" || typ == "focusout" }

// focusLost returns the blur and focusout listeners of ls.
func focusLost(ls []listener) []listener {
	var out []listener
	for _, l := range ls {
		if isFocusLoss(l.typ) {
			out = append(out, l)
		}
	}
	return out
}

// removedHandlers returns the handlers of a node that has just been removed.
func (c *Context) removedHandlers(n NodeID, typ string) (hs []Handler) {
	for _, m := range append([]map[NodeID][]listener{c.departed}, c.releasing...) {
		for _, l := range m[n] {
			if l.typ == typ {
				hs = append(hs, l.h)
			}
		}
	}
	return hs
}

// mouseDefaults completes a pointer event from a host that knows only mice
// (Pointer Events 3, the mouse's pointer id, contact size and pressure).
func mouseDefaults(ev *Event) {
	if ev.PointerType != "" {
		return
	}
	if i, ok := domevents.Element[ev.Type]; !ok || i.Payload != domevents.Pointer {
		return
	}
	ev.PointerType, ev.PointerID, ev.IsPrimary = "mouse", 1, true
	ev.Width, ev.Height = 1, 1
	if ev.Buttons != 0 {
		ev.Pressure = 0.5
	}
}

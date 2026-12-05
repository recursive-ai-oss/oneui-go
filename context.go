package oneui

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"recursiveai.org/go/oneui/changeset"
)

// Node names a node of the document. It is [changeset.NodeID].
type Node = changeset.NodeID

// Root is the container the sink owns; top-level components are inserted
// into it.
const Root = changeset.Root

// Event is a DOM event reported by the sink. It is [changeset.Event].
type Event = changeset.Event

// The payload names templates use for handler parameters. Every payload is the
// one [Event] struct; the aliases only let generated code spell the type a
// handler declares.
type (
	// MouseEvent is an [Event] of a mouse type; see [changeset.Event] for its fields.
	MouseEvent = Event
	// KeyboardEvent is an [Event] of keydown or keyup.
	KeyboardEvent = Event
	// InputEvent is an [Event] of input or change.
	InputEvent = Event
	// FocusEvent is an [Event] of focus, blur, focusin or focusout.
	FocusEvent = Event
	// DomEvent is any other [Event].
	DomEvent = Event
)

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
	// ErrNoQueries is returned by a layout or focus query when neither the
	// sink nor the context supplies [changeset.Queries]. It wraps
	// [ErrInvalidOperation].
	ErrNoQueries = fmt.Errorf("%w: the document answers no queries", ErrInvalidOperation)
	// ErrNoScheduler is returned by a timer call on a context with no
	// scheduler. It wraps [ErrInvalidOperation].
	ErrNoScheduler = fmt.Errorf("%w: the context has no scheduler", ErrInvalidOperation)
	// ErrUnbound is returned by a [Ref] method called before the element is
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
// fn to run once after delay and returns a function that cancels it (safe to
// call more than once, and after fn ran). The host chooses the clock: a
// [Loop] for real time, a [ManualScheduler] for tests.
type Scheduler interface {
	Schedule(delay time.Duration, fn func()) (cancel func())
}

// Option configures [New].
type Option func(*Context)

// WithScheduler sets the scheduler timers use.
func WithScheduler(s Scheduler) Option { return func(c *Context) { c.sched = s } }

// WithQueries sets where layout and focus queries are answered. By default
// they go to the sink, when it implements [changeset.Queries].
func WithQueries(q changeset.Queries) Option { return func(c *Context) { c.queries = q } }

// WithDiagnostics sets a function that receives problems the context cannot
// return to a caller: a sink refusing a set, an event for a node with no
// listener, an Update that never settles. The default drops them (see
// [Context.Err]).
func WithDiagnostics(f func(error)) Option { return func(c *Context) { c.diag = f } }

// SourceLocation says where an element was written in its template. Debug
// builds record it for hot reload and tooling.
type SourceLocation struct {
	File string
	Line int
	Col  int
}

type listener struct {
	id   uint64
	typ  string
	h    Handler
	node Node
}

// Listener identifies one handler added with [Context.AddListener].
type Listener struct {
	ctx  *Context
	id   uint64
	node Node
}

// Context owns the document connection of one component tree: it allocates
// node ids, records the changes components make, batches them into change
// sets for the sink, routes the sink's events back to handlers, runs timers
// and answers layout queries.
//
// A Context and everything attached to it belong to one goroutine (the UI
// goroutine). To call in from others, use [Loop.Post] or a host's equivalent.
type Context struct {
	sink    changeset.Sink
	queries changeset.Queries
	sched   Scheduler
	diag    func(error)

	next    Node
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
	listeners map[Node][]listener
	nextL     uint64
	sources   map[Node]SourceLocation
	noQueries bool
	sheets    map[string]struct{}
}

type inboxEvent struct {
	node Node
	ev   *Event
}

// New returns a context that writes to sink. The first node it allocates has
// id 2; [Root] is the sink's.
func New(sink changeset.Sink, opts ...Option) *Context {
	c := &Context{sink: sink, next: changeset.FirstID, listeners: map[Node][]listener{}}
	for _, o := range opts {
		o(c)
	}
	if c.queries == nil {
		if q, ok := sink.(changeset.Queries); ok {
			c.queries = q
		}
	}
	return c
}

// Err returns the first error the sink returned since the last call to Err
// and clears it. Errors also go to the diagnostics function when set.
func (c *Context) Err() error {
	e := c.err
	c.err = nil
	return e
}

// Report sends a problem to the diagnostics function and remembers it for
// [Context.Err] (the first one is kept). Generated code uses it for errors it
// cannot return to a caller. A nil error is ignored.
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

// HasScheduler reports whether timers can be started.
func (c *Context) HasScheduler() bool { return c.sched != nil }

// SetQueries sets where queries are answered; nil removes them, even the
// sink's.
func (c *Context) SetQueries(q changeset.Queries) { c.queries = q; c.noQueries = q == nil }

// HasQueries reports whether layout and focus queries can be answered.
func (c *Context) HasQueries() bool { return c.queries != nil && !c.noQueries }

// ---- recording ---------------------------------------------------------------

func (c *Context) record(ch changeset.Change) {
	c.pending = append(c.pending, ch)
	if c.depth == 0 && !c.flushing {
		c.flush()
	}
}

func (c *Context) alloc() Node {
	id := c.next
	c.next++
	return id
}

// CreateElement creates a detached HTML element with the lower-case tag.
func (c *Context) CreateElement(tag string) Node {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateElement, Node: id, Name: tag})
	return id
}

// CreateElementNS creates a detached element in a namespace, for SVG
// ([changeset.SVGNamespace]); name keeps its case ("linearGradient").
func (c *Context) CreateElementNS(ns, name string) Node {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateElementNS, Node: id, Name: name, Value: ns})
	return id
}

// CreateText creates a detached text node.
func (c *Context) CreateText(text string) Node {
	id := c.alloc()
	c.nodes.add(id)
	c.record(changeset.Change{Kind: changeset.CreateText, Node: id, Value: text})
	return id
}

// Insert puts the detached child into parent before the sibling before, or at
// the end when before is 0.
func (c *Context) Insert(parent, child, before Node) {
	c.nodes.link(parent, child, before)
	c.record(changeset.Change{Kind: changeset.Insert, Node: parent, Other: child, Before: before})
}

// Move repositions a node already in the tree (identity and listeners kept).
func (c *Context) Move(parent, child, before Node) {
	c.nodes.link(parent, child, before)
	c.record(changeset.Change{Kind: changeset.Move, Node: parent, Other: child, Before: before})
}

// Remove destroys the node's subtree and its listeners. Removing a node that
// is already gone does nothing.
func (c *Context) Remove(n Node) {
	if !c.nodes.alive(n) {
		return
	}
	c.nodes.kill(n, func(id Node) {
		delete(c.listeners, id)
		delete(c.sources, id)
	})
	c.record(changeset.Change{Kind: changeset.Remove, Node: n})
}

// SetAttribute sets an attribute. Name "class" replaces the class list.
func (c *Context) SetAttribute(n Node, name, value string) {
	c.record(changeset.Change{Kind: changeset.SetAttribute, Node: n, Name: name, Value: value})
}

// RemoveAttribute removes an attribute.
func (c *Context) RemoveAttribute(n Node, name string) {
	c.record(changeset.Change{Kind: changeset.RemoveAttribute, Node: n, Name: name})
}

// SetText sets the data of a text node.
func (c *Context) SetText(n Node, text string) {
	c.record(changeset.Change{Kind: changeset.SetText, Node: n, Value: text})
}

// SetClass adds the class when on is true and removes it otherwise.
func (c *Context) SetClass(n Node, class string, on bool) {
	k := changeset.RemoveClass
	if on {
		k = changeset.AddClass
	}
	c.record(changeset.Change{Kind: k, Node: n, Name: class})
}

// SetStyle sets one inline style property (or a --custom property).
func (c *Context) SetStyle(n Node, property, value string) {
	c.record(changeset.Change{Kind: changeset.SetStyle, Node: n, Name: property, Value: value})
}

// RemoveStyle removes one inline style property.
func (c *Context) RemoveStyle(n Node, property string) {
	c.record(changeset.Change{Kind: changeset.RemoveStyle, Node: n, Name: property})
}

// SetProperty sets a DOM property ("value", "checked") from its text form;
// "checked" takes "true" or "false".
func (c *Context) SetProperty(n Node, name, value string) {
	c.record(changeset.Change{Kind: changeset.SetProperty, Node: n, Name: name, Value: value})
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
func (c *Context) Focus(n Node) { c.record(changeset.Change{Kind: changeset.Focus, Node: n}) }

// Align is a scroll alignment: AlignStart, AlignCenter, AlignEnd or
// AlignNearest.
type Align string

// The scroll alignments of CSSOM View's ScrollIntoViewOptions.
const (
	AlignStart   Align = "start"
	AlignCenter  Align = "center"
	AlignEnd     Align = "end"
	AlignNearest Align = "nearest"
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
func (c *Context) ScrollIntoView(n Node, block, inline Align, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollIntoView, Node: n, Name: string(block), Value: string(inline), Other: Node(b)})
}

func fmtPx(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// ScrollTo is element.scrollTo({left, top, behavior}); a nil axis stays where
// it is.
func (c *Context) ScrollTo(n Node, left, top *float64, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollTo, Node: n, Name: fmtPx(left), Value: fmtPx(top), Other: Node(b)})
}

// ScrollBy is element.scrollBy({left: dx, top: dy, behavior}).
func (c *Context) ScrollBy(n Node, dx, dy float64, b Behavior) {
	c.record(changeset.Change{Kind: changeset.ScrollBy, Node: n, Name: fmtPx(&dx), Value: fmtPx(&dy), Other: Node(b)})
}

// NoteSource records where a node was written in its template.
func (c *Context) NoteSource(n Node, loc SourceLocation) {
	if c.sources == nil {
		c.sources = map[Node]SourceLocation{}
	}
	c.sources[n] = loc
}

// Source returns the location recorded for a node, if any.
func (c *Context) Source(n Node) (SourceLocation, bool) {
	l, ok := c.sources[n]
	return l, ok
}

// ---- listeners ---------------------------------------------------------------

// AddListener reports events of DOM type typ on n to h. Handlers on one node
// and type run in the order they were added. The sink is told once per node
// and type, when the first handler is added.
func (c *Context) AddListener(n Node, typ string, h Handler) Listener {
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
// diagnostics function.
//
// Dispatch implements [changeset.Dispatcher]. An event that arrives while the
// sink is applying a set is queued and delivered when the set has been
// applied, so a sink is never re-entered.
func (c *Context) Dispatch(n Node, ev *Event) {
	if c.applying {
		c.inbox = append(c.inbox, inboxEvent{n, ev})
		return
	}
	var hs []Handler
	for _, l := range c.listeners[n] {
		if l.typ == ev.Type {
			hs = append(hs, l.h)
		}
	}
	if len(hs) == 0 {
		c.report(fmt.Errorf("oneui: event %q for node %d, which has no listener of that type", ev.Type, n))
		return
	}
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
	c.BeginBatch()
	ok := false
	defer func() {
		if ok {
			c.EndBatch()
		} else if c.depth > 0 {
			c.depth--
		}
	}()
	fn()
	ok = true
}

// BeginBatch starts a batch; pair it with [Context.EndBatch].
func (c *Context) BeginBatch() { c.depth++ }

// EndBatch ends a batch. When it is the outermost, dirty bindings run and the
// result is committed.
func (c *Context) EndBatch() {
	if c.depth == 0 {
		return
	}
	c.depth--
	if c.depth == 0 {
		c.flush()
	}
}

// InBatch reports whether a batch is open.
func (c *Context) InBatch() bool { return c.depth > 0 }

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
		for _, e := range inbox {
			c.Dispatch(e.node, e.ev)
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
	if len(c.pending) == 0 {
		return
	}
	c.seq++
	c.buf = append(c.buf[:0], c.pending...)
	c.pending = c.pending[:0]
	c.applying = true
	err := c.sink.Apply(changeset.ChangeSet{Version: changeset.Version, Sequence: c.seq, Changes: c.buf})
	c.applying = false
	c.report(err)
}

// ---- timers ------------------------------------------------------------------

// Timer is a pending timeout or interval.
type Timer struct {
	cancel  func()
	stopped bool
}

// Stop cancels the timer. It is safe to call more than once and from inside
// the timer's own callback.
func (t *Timer) Stop() {
	if t == nil || t.stopped {
		return
	}
	t.stopped = true
	if t.cancel != nil {
		t.cancel()
	}
}

// SetTimeout runs fn once after d, as one batch (like an event handler). It
// returns [ErrNoScheduler] when the context has no scheduler.
func (c *Context) SetTimeout(d time.Duration, fn func()) (*Timer, error) {
	if c.sched == nil {
		return nil, ErrNoScheduler
	}
	t := &Timer{}
	t.cancel = c.sched.Schedule(d, func() {
		if t.stopped {
			return
		}
		t.stopped = true
		c.Batch(fn)
	})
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
		t.cancel = c.sched.Schedule(d, func() {
			if t.stopped {
				return
			}
			arm()
			c.Batch(fn)
		})
	}
	arm()
	return t, nil
}

// ---- queries -------------------------------------------------------------------

func (c *Context) ask() (changeset.Queries, error) {
	if !c.HasQueries() {
		return nil, ErrNoQueries
	}
	if err := c.Commit(); err != nil {
		return nil, err
	}
	return c.queries, nil
}

// Rect returns the node's border box in viewport coordinates (CSS px); ok is
// false for an element with no box. Like every query it commits first.
func (c *Context) Rect(n Node) (r changeset.Rect, ok bool, err error) {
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
func (c *Context) ScrollMetrics(n Node) (m changeset.ScrollMetrics, ok bool, err error) {
	q, err := c.ask()
	if err != nil {
		return m, false, err
	}
	m, ok = q.ScrollMetrics(n)
	return m, ok, nil
}

// Tabbable lists the elements inside root that Tab reaches, in sequential
// focus order.
func (c *Context) Tabbable(root Node) ([]Node, error) {
	q, err := c.ask()
	if err != nil {
		return nil, err
	}
	return q.TabbableNodes(root), nil
}

// FocusFirstTabbable records a Focus for the first tabbable element inside
// root and reports whether there was one.
func (c *Context) FocusFirstTabbable(root Node) (bool, error) {
	ns, err := c.Tabbable(root)
	if err != nil || len(ns) == 0 {
		return false, err
	}
	c.Focus(ns[0])
	return true, nil
}

// ActiveElement returns document.activeElement, or 0 for none.
func (c *Context) ActiveElement() (Node, error) {
	q, err := c.ask()
	if err != nil {
		return 0, err
	}
	return q.ActiveElement(), nil
}

// Contains is Node.contains (inclusive).
func (c *Context) Contains(ancestor, n Node) (bool, error) {
	q, err := c.ask()
	if err != nil {
		return false, err
	}
	return q.Contains(ancestor, n), nil
}

// IsInert reports whether the node or an ancestor has the inert attribute.
func (c *Context) IsInert(n Node) (bool, error) {
	q, err := c.ask()
	if err != nil {
		return false, err
	}
	return q.IsInert(n), nil
}

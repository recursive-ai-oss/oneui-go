// Package oneui is the component runtime: it mounts components, tracks their
// state, routes events, runs timers and writes every mutation to a document as
// a stream of change sets ([recursiveai.org/go/oneui/changeset]).
//
// # Two layers
//
// The low level is [Context]: allocate nodes, record changes, batch and commit
// them, add listeners, schedule timers, ask layout questions. It needs no
// templates; hand-written components and tools use it directly.
//
// The happy path is a component: a Go struct that embeds [Base] and implements
// [Component]. `oneui generate` writes that code from an HTML template,
// scoped CSS and the struct: Build creates the nodes once, state setters call
// [Base.Invalidate] with the state's bit, and Update rewrites only the nodes
// bound to the state that changed. Nothing is diffed and nothing is reflected.
//
// # What generated code calls
//
// The contract between the generator and this package is the exported API
// declared in this file and context.go. In the order generated code uses it:
//
//   - A component embeds [Base] and implements [Component.Build] and
//     [Component.Update]. State lives in plain fields behind generated
//     setters; a setter that changes the value calls [Base.Invalidate](bit),
//     with bit < 64 numbering the component's state.
//   - Build(parent, before) creates elements with [Context.CreateElement] (or
//     CreateElementNS inside <svg>), sets static attributes, adds listeners
//     with [Context.AddListener], builds child nodes and components
//     ([Base.Mount]), inserts the finished subtree into parent before the
//     sibling before (0 appends) and calls [Base.Adopt] for each top-level node
//     it inserted, so unmounting removes them.
//   - Update(dirty) runs when state bits are set: for each bit it writes the
//     nodes that read that state with SetText, SetAttribute, SetClass,
//     SetStyle and SetProperty, and reconciles each-blocks with [Rows].
//   - Element references are [Ref] fields bound with [Ref.Bind].
//   - Lifecycle: optional [Mounter] and [Disposer] methods.
//   - Timers: [Base.SetTimeout] and [Base.SetInterval]; they stop when the
//     component is unmounted.
//
// # Threading
//
// A [Context], its components and the document they write to belong to one
// goroutine. Use [Loop] to give them one and [Loop.Post] to call in from
// others.
package oneui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"recursiveai.org/go/oneui/changeset"
)

// Component is a unit of UI: a struct that embeds [Base]. The methods are
// written by `oneui generate` (or by hand for a low-level component).
type Component interface {
	// Build creates the component's nodes and inserts them into parent
	// before the sibling before (0 appends). It runs once, when the
	// component is mounted, and must not query layout.
	Build(parent, before Node)
	// Update brings the nodes bound to changed state in line with it. dirty
	// has bit i set when state i changed since the last update. It must not
	// query layout.
	Update(dirty uint64)

	base() *Base
}

// Mounter is implemented by components that want a callback after the commit
// that mounted them.
type Mounter interface{ OnMounted() }

// Disposer is implemented by components that want a callback when they are
// unmounted, after their timers stopped. A parent's OnDisposed runs before its
// children's.
type Disposer interface{ OnDisposed() }

// Base is embedded in every component. The zero value is ready; a component
// must not be copied after it is mounted.
type Base struct {
	ctx       *Context
	self      Component
	owner     Component
	dirty     uint64
	queued    bool
	mounted   bool
	children  []Component
	roots     []Node
	timers    []*Timer
	aux       any
	atDispose []func()
}

// base seals [Component]: only types that embed Base implement it.
//
//lint:ignore U1000 called through the Component interface
func (b *Base) base() *Base { return b }

// Aux returns the value stored with [Base.SetAux]: a slot for generated code
// to hang per-component data on (hot-reload tables, scope ids). Nil by default.
func (b *Base) Aux() any { return b.aux }

// SetAux stores a value for [Base.Aux].
func (b *Base) SetAux(v any) { b.aux = v }

// AtDispose registers fn to run when the component is unmounted, in
// registration order, before its OnDisposed and before its children are
// disposed.
func (b *Base) AtDispose(fn func()) { b.atDispose = append(b.atDispose, fn) }

// Context returns the context the component is mounted in, or nil before it
// is mounted.
func (b *Base) Context() *Context { return b.ctx }

// IsMounted reports whether the component is mounted: its Build has run and it
// has not been unmounted.
func (b *Base) IsMounted() bool { return b.mounted }

// Invalidate marks state bit (0 to 63) changed and schedules an Update: at the
// end of the open batch, or at once when none is open. Before the component
// is mounted it does nothing, because Build reads the current state.
func (b *Base) Invalidate(bit uint) {
	if b.ctx == nil || !b.mounted {
		return
	}
	b.dirty |= 1 << (bit & 63)
	b.ctx.invalidate(b)
}

// InvalidateAll marks every state bit changed.
func (b *Base) InvalidateAll() {
	if b.ctx == nil || !b.mounted {
		return
	}
	b.dirty = math.MaxUint64
	b.ctx.invalidate(b)
}

// Adopt records a node the component inserted at its top level, so that
// unmounting the component removes it.
func (b *Base) Adopt(n Node) { b.roots = append(b.roots, n) }

// Mount builds child into parent before the sibling before (0 appends) as a
// child component of b's: it is unmounted with b. It returns an error for a
// nil or already mounted child, or when b is not mounted in a context.
func (b *Base) Mount(child Component, parent, before Node) error {
	if b.ctx == nil {
		return fmt.Errorf("%w: the parent component is not mounted", ErrInvalidOperation)
	}
	return b.ctx.mount(b.self, child, parent, before)
}

// Unmount unmounts a child component mounted with [Base.Mount] and removes
// its nodes.
func (b *Base) Unmount(child Component) error {
	if b.ctx == nil {
		return fmt.Errorf("%w: the parent component is not mounted", ErrInvalidOperation)
	}
	return b.ctx.Unmount(child)
}

// Batch runs fn as one batch of the component's context; see [Context.Batch].
func (b *Base) Batch(fn func()) {
	if b.ctx == nil {
		fn()
		return
	}
	b.ctx.Batch(fn)
}

// SetTimeout runs fn once after d, as one batch, unless the component is
// unmounted first. It returns [ErrNoScheduler] when the context has none and
// an [ErrInvalidOperation] error when the component is not mounted.
func (b *Base) SetTimeout(d time.Duration, fn func()) (*Timer, error) {
	if b.ctx == nil {
		return nil, fmt.Errorf("%w: the component is not mounted", ErrInvalidOperation)
	}
	t, err := b.ctx.SetTimeout(d, fn)
	if err == nil {
		b.timers = append(b.timers, t)
	}
	return t, err
}

// SetInterval runs fn every d, as one batch each time, until the component is
// unmounted or the timer stopped. Errors as for [Base.SetTimeout].
func (b *Base) SetInterval(d time.Duration, fn func()) (*Timer, error) {
	if b.ctx == nil {
		return nil, fmt.Errorf("%w: the component is not mounted", ErrInvalidOperation)
	}
	t, err := b.ctx.SetInterval(d, fn)
	if err == nil {
		b.timers = append(b.timers, t)
	}
	return t, err
}

// Mount builds a top-level component into the root container and commits.
// Its OnMounted runs after the commit. It returns an error for a nil or
// already mounted component.
func (c *Context) Mount(comp Component) error { return c.mount(nil, comp, Root, 0) }

// MountAt is [Context.Mount] into another parent, before a sibling (0 appends).
func (c *Context) MountAt(comp Component, parent, before Node) error {
	return c.mount(nil, comp, parent, before)
}

func (c *Context) mount(owner, comp Component, parent, before Node) error {
	if comp == nil {
		return fmt.Errorf("%w: nil component", ErrInvalidOperation)
	}
	b := comp.base()
	if b.ctx != nil {
		return fmt.Errorf("%w: the component is already mounted", ErrInvalidOperation)
	}
	b.ctx, b.self, b.owner = c, comp, owner
	if owner != nil {
		ob := owner.base()
		ob.children = append(ob.children, comp)
	}
	c.BeginBatch()
	prev := c.updating
	c.updating = true
	comp.Build(parent, before)
	c.updating = prev
	b.dirty = 0
	b.mounted = true
	if m, ok := comp.(Mounter); ok {
		c.AfterCommit(func() {
			if b.mounted {
				m.OnMounted()
			}
		})
	}
	c.EndBatch()
	return nil
}

// Unmount unmounts a component: its timers stop, OnDisposed runs (parents
// before children), its children are disposed and the nodes it adopted are
// removed. Unmounting a
// component that is not mounted does nothing.
func (c *Context) Unmount(comp Component) error {
	if comp == nil {
		return fmt.Errorf("%w: nil component", ErrInvalidOperation)
	}
	b := comp.base()
	if b.ctx != c {
		if b.ctx == nil {
			return nil
		}
		return fmt.Errorf("%w: the component belongs to another context", ErrInvalidOperation)
	}
	c.Batch(func() { c.dispose(b, true) })
	return nil
}

func (c *Context) dispose(b *Base, removeNodes bool) {
	for _, t := range b.timers {
		t.Stop()
	}
	b.timers = nil
	wasMounted := b.mounted
	b.mounted = false
	b.dirty = 0
	// Parents are disposed before their children.
	fns := b.atDispose
	b.atDispose = nil
	for _, fn := range fns {
		fn()
	}
	if d, ok := b.self.(Disposer); ok && wasMounted {
		d.OnDisposed()
	}
	for len(b.children) > 0 {
		ch := b.children[0]
		b.children = b.children[1:]
		c.dispose(ch.base(), false) // the parent's nodes contain the child's
	}
	if removeNodes {
		for _, n := range b.roots {
			c.Remove(n)
		}
	}
	b.roots = nil
	if o := b.owner; o != nil {
		ob := o.base()
		for i, x := range ob.children {
			if x.base() == b {
				ob.children = append(ob.children[:i], ob.children[i+1:]...)
				break
			}
		}
	}
	b.ctx, b.self, b.owner = nil, nil, nil
}

// ---- element references -----------------------------------------------------

// Ref is a reference to an element of a template (ref="{Member}"). The
// generated Build binds it; a method on an unbound Ref returns [ErrUnbound].
// A Ref becomes unbound when its element is removed.
type Ref struct {
	ctx  *Context
	node Node
}

// Bind points the reference at node n of context ctx.
func (r *Ref) Bind(ctx *Context, n Node) { r.ctx, r.node = ctx, n }

// Unbind clears the reference.
func (r *Ref) Unbind() { r.ctx, r.node = nil, 0 }

// IsBound reports whether the element exists.
func (r *Ref) IsBound() bool { return r.ctx != nil && r.node != 0 && r.ctx.nodes.alive(r.node) }

// Node returns the element's node id, or 0 when unbound.
func (r *Ref) Node() Node {
	if !r.IsBound() {
		return 0
	}
	return r.node
}

func (r *Ref) check() error {
	if !r.IsBound() {
		return ErrUnbound
	}
	return nil
}

// Focus focuses the element, as element.focus().
func (r *Ref) Focus() error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.Focus(r.node)
	return nil
}

// ScrollIntoView is element.scrollIntoView; see [Context.ScrollIntoView].
func (r *Ref) ScrollIntoView(block, inline Align, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollIntoView(r.node, block, inline, b)
	return nil
}

// ScrollTo is element.scrollTo; see [Context.ScrollTo].
func (r *Ref) ScrollTo(left, top *float64, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollTo(r.node, left, top, b)
	return nil
}

// ScrollBy is element.scrollBy; see [Context.ScrollBy].
func (r *Ref) ScrollBy(dx, dy float64, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollBy(r.node, dx, dy, b)
	return nil
}

// SetScrollLeft is `element.scrollLeft = v`: a ScrollTo that leaves the
// vertical axis alone.
func (r *Ref) SetScrollLeft(v float64) error { return r.ScrollTo(&v, nil, BehaviorAuto) }

// SetScrollTop is `element.scrollTop = v`: a ScrollTo that leaves the
// horizontal axis alone.
func (r *Ref) SetScrollTop(v float64) error { return r.ScrollTo(nil, &v, BehaviorAuto) }

// Rect is getBoundingClientRect: the border box in viewport coordinates; ok is
// false for an element with no box.
func (r *Ref) Rect() (rect changeset.Rect, ok bool, err error) {
	if err := r.check(); err != nil {
		return rect, false, err
	}
	return r.ctx.Rect(r.node)
}

// ScrollMetrics returns the element's scroll offsets and extents.
func (r *Ref) ScrollMetrics() (m changeset.ScrollMetrics, ok bool, err error) {
	if err := r.check(); err != nil {
		return m, false, err
	}
	return r.ctx.ScrollMetrics(r.node)
}

// Tabbable lists the elements inside this one that Tab reaches, in order.
func (r *Ref) Tabbable() ([]Node, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	return r.ctx.Tabbable(r.node)
}

// FocusFirstTabbable focuses the first tabbable element inside this one.
func (r *Ref) FocusFirstTabbable() (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.FocusFirstTabbable(r.node)
}

// Contains is Node.contains (inclusive) for another node.
func (r *Ref) Contains(n Node) (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.Contains(r.node, n)
}

// IsInert reports whether the element or an ancestor is inert.
func (r *Ref) IsInert() (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.IsInert(r.node)
}

// ---- keyed rows ------------------------------------------------------------------

// ErrDuplicateKey is returned by [Rows.Sync] when a key appears twice.
var ErrDuplicateKey = errors.New("oneui: duplicate key in a keyed list")

// RowOps are the callbacks of [Rows]. R is whatever the generated code keeps
// per row (its nodes, its child component).
type RowOps[K comparable, R any] struct {
	// Create builds the row for the key at position index and inserts its
	// nodes before the sibling before (0 appends).
	Create func(index int, key K, before Node) R
	// Move moves the row's nodes before the sibling before (0 appends).
	Move func(row R, before Node)
	// Remove removes the row's nodes and disposes what it holds.
	Remove func(row R)
	// First returns the row's first node, the anchor for the row before it.
	First func(row R) Node
}

// Rows reconciles a keyed list of rows with new keys using the fewest
// changes: rows whose key is gone are removed, new rows are created from the
// last to the first, and of the rows that stay only those outside the longest
// run already in order are moved.
type Rows[K comparable, R any] struct {
	ops  RowOps[K, R]
	end  Node
	keys []K
	rows []R
}

// NewRows returns an empty list whose rows come before the node end (0 for
// the end of the parent).
func NewRows[K comparable, R any](ops RowOps[K, R], end Node) *Rows[K, R] {
	return &Rows[K, R]{ops: ops, end: end}
}

// Len returns the number of rows.
func (r *Rows[K, R]) Len() int { return len(r.rows) }

// Row returns the row at position i.
func (r *Rows[K, R]) Row(i int) R { return r.rows[i] }

// Sync makes the rows match keys. A duplicate key returns [ErrDuplicateKey]
// and changes nothing.
func (r *Rows[K, R]) Sync(keys []K) error {
	newPos := make(map[K]int, len(keys))
	for i, k := range keys {
		if _, dup := newPos[k]; dup {
			return ErrDuplicateKey
		}
		newPos[k] = i
	}
	oldIdx := make(map[K]int, len(r.keys))
	for i, k := range r.keys {
		oldIdx[k] = i
	}
	for i, k := range r.keys {
		if _, ok := newPos[k]; !ok {
			r.ops.Remove(r.rows[i])
		}
	}
	// Old positions of the new keys, in new order (-1 for new rows).
	old := make([]int, len(keys))
	for i, k := range keys {
		if j, ok := oldIdx[k]; ok {
			old[i] = j
		} else {
			old[i] = -1
		}
	}
	stable := StableRows(old)
	rows := make([]R, len(keys))
	anchor := r.end
	for i := len(keys) - 1; i >= 0; i-- {
		if old[i] < 0 {
			rows[i] = r.ops.Create(i, keys[i], anchor)
		} else {
			rows[i] = r.rows[old[i]]
			if !stable[i] {
				r.ops.Move(rows[i], anchor)
			}
		}
		anchor = r.ops.First(rows[i])
	}
	r.keys = append(r.keys[:0], keys...)
	r.rows = rows
	return nil
}

// Clear removes every row.
func (r *Rows[K, R]) Clear() {
	for _, row := range r.rows {
		r.ops.Remove(row)
	}
	r.keys, r.rows = nil, nil
}

// StableRows marks which entries of positions form the longest strictly
// increasing run, ignoring negative entries (new rows). The marked rows can
// stay where they are; the others must move.
func StableRows(positions []int) []bool {
	n := len(positions)
	stable := make([]bool, n)
	if n == 0 {
		return stable
	}
	tails := make([]int, 0, n) // index into positions of the smallest tail per length
	prev := make([]int, n)
	for i, p := range positions {
		prev[i] = -1
		if p < 0 {
			continue
		}
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if positions[tails[mid]] < p {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	if len(tails) > 0 {
		for k := tails[len(tails)-1]; k >= 0; k = prev[k] {
			stable[k] = true
		}
	}
	return stable
}

// ---- formatting ---------------------------------------------------------------------

// Format renders a template value as text with no locale: nil is empty, a
// bool is "true" or "false", integers are decimal, floats use the shortest
// representation that round-trips, a fmt.Stringer or error uses its method,
// anything else uses fmt.Sprint. Generated code uses it for {expr} text.
func Format(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int8, int16, int32, int64:
		return strconv.FormatInt(toInt64(x), 10)
	case uint, uint8, uint16, uint32, uint64:
		return strconv.FormatUint(toUint64(x), 10)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case fmt.Stringer:
		return x.String()
	case error:
		return x.Error()
	}
	return fmt.Sprint(v)
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	}
	return v.(int64)
}

func toUint64(v any) uint64 {
	switch x := v.(type) {
	case uint:
		return uint64(x)
	case uint8:
		return uint64(x)
	case uint16:
		return uint64(x)
	case uint32:
		return uint64(x)
	}
	return v.(uint64)
}

package oneui

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"recursiveai.org/go/oneui/changeset"
)

// Component is a unit of UI: a struct that embeds [Base]. The methods are
// written by `oneui generate` (or by hand for a low-level component).
//
// Component is sealed on purpose: it has an unexported method that only
// [Base] provides, so every component embeds Base and the runtime can keep its
// lifecycle state in one place without asking each implementation to get it
// right. A hand-written component embeds Base and implements Build and Update;
// see the Component example.
type Component interface {
	// Build creates the component's nodes and inserts them into parent
	// before the sibling before ([Append] for the end). It runs once, when the
	// component is mounted, and must not query layout.
	Build(parent, before NodeID)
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
	roots     []NodeID
	timers    []*Timer
	rt        any
	htmlSlots any // slot content a parent hands a child it renders to HTML
	atDispose []func()
}

// base seals [Component]: only types that embed Base implement it.
//
//lint:ignore U1000 called through the Component interface
func (b *Base) base() *Base { return b }

// Runtime returns the value stored with [Base.SetRuntime].
//
// For generated code. It is the slot where the generated component keeps its
// update scope, and application code that overwrites it breaks every later
// Update of the component, which then panics naming the component. Nil until
// the generated Build sets it.
func (b *Base) Runtime() any { return b.rt }

// SetRuntime stores the value for [Base.Runtime]. For generated code; see
// Runtime.
func (b *Base) SetRuntime(v any) { b.rt = v }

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

// SetHTMLSlots stores the slot content a parent passes to a child it is about to render with
// RenderHTML. It is for generated code and kept apart from [Base.SetRuntime], which a component may
// use for its own purposes.
func (b *Base) SetHTMLSlots(v any) { b.htmlSlots = v }

// HTMLSlots returns what [Base.SetHTMLSlots] stored, or nil. It is for generated code.
func (b *Base) HTMLSlots() any { return b.htmlSlots }

// Adopt records a node the component inserted at its top level, so that
// unmounting the component removes it. For generated code and hand-written
// components that build nodes in Build.
func (b *Base) Adopt(n NodeID) { b.roots = append(b.roots, n) }

// Mount builds child into parent before the sibling before ([Append] for the end) as a
// child component of b's: it is unmounted with b. It returns an error for a
// nil or already mounted child, or when b is not mounted in a context. For
// generated code and components that nest others; a top-level component is
// mounted with [Context.Mount].
func (b *Base) Mount(parent NodeID, child Component, before NodeID) error {
	if b.ctx == nil {
		return fmt.Errorf("%w: the parent component is not mounted", ErrInvalidOperation)
	}
	return b.ctx.mount(b.self, child, parent, before)
}

// Unmount unmounts a child component mounted with [Base.Mount] and removes
// its nodes. For generated code, with Mount.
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
// already mounted component, and the error of a typed custom element whose
// proxy could not be had once the commit is applied, as a [*MountError]
// (errors.Is finds [ErrNoProxyHost] or [ErrProxyType] in it): the component is
// mounted then, its nodes are in the document and its other bindings work, and
// the error is a report, not a rollback.
func (c *Context) Mount(comp Component) error { return c.mount(nil, comp, Root, Append) }

// MountAt is [Context.Mount] into another parent, before a sibling ([Append] for the end).
func (c *Context) MountAt(parent NodeID, comp Component, before NodeID) error {
	return c.mount(nil, comp, parent, before)
}

func (c *Context) mount(owner, comp Component, parent, before NodeID) error {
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
	top := c.depth == 0
	if top {
		c.proxyErr = nil
	}
	c.beginBatch()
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
	c.endBatch()
	if top {
		// A typed element whose proxy could not be had is found after the commit that
		// created it was applied; the component stays mounted.
		err := c.proxyErr
		c.proxyErr = nil
		return err
	}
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

// ElementRef is a reference to an element of a template (ref="{Member}"). The
// generated Build binds it; a method on an unbound ElementRef returns [ErrUnbound].
// An ElementRef becomes unbound when its element is removed.
type ElementRef struct {
	ctx  *Context
	node NodeID
}

// Bind points the reference at node n of context ctx.
func (r *ElementRef) Bind(ctx *Context, n NodeID) { r.ctx, r.node = ctx, n }

// Unbind clears the reference.
func (r *ElementRef) Unbind() { r.ctx, r.node = nil, 0 }

// IsBound reports whether the element exists.
func (r *ElementRef) IsBound() bool { return r.ctx != nil && r.node != 0 && r.ctx.nodes.alive(r.node) }

// NodeID returns the element's node id, or 0 when unbound.
func (r *ElementRef) Node() NodeID {
	if !r.IsBound() {
		return 0
	}
	return r.node
}

func (r *ElementRef) check() error {
	if !r.IsBound() {
		return ErrUnbound
	}
	return nil
}

// Focus focuses the element, as element.focus().
func (r *ElementRef) Focus() error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.Focus(r.node)
	return nil
}

// ScrollIntoView is element.scrollIntoView; see [Context.ScrollIntoView].
func (r *ElementRef) ScrollIntoView(block, inline ScrollAlign, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollIntoView(r.node, block, inline, b)
	return nil
}

// ScrollTo is element.scrollTo; see [Context.ScrollTo].
func (r *ElementRef) ScrollTo(left, top *float64, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollTo(r.node, left, top, b)
	return nil
}

// ScrollBy is element.scrollBy; see [Context.ScrollBy].
func (r *ElementRef) ScrollBy(dx, dy float64, b Behavior) error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ScrollBy(r.node, dx, dy, b)
	return nil
}

// SetScrollLeft is `element.scrollLeft = v`: a ScrollTo that leaves the
// vertical axis alone.
func (r *ElementRef) SetScrollLeft(v float64) error { return r.ScrollTo(&v, nil, BehaviorAuto) }

// SetScrollTop is `element.scrollTop = v`: a ScrollTo that leaves the
// horizontal axis alone.
func (r *ElementRef) SetScrollTop(v float64) error { return r.ScrollTo(nil, &v, BehaviorAuto) }

// Rect is getBoundingClientRect: the border box in viewport coordinates; ok is
// false for an element with no box.
func (r *ElementRef) Rect() (rect changeset.Rect, ok bool, err error) {
	if err := r.check(); err != nil {
		return rect, false, err
	}
	return r.ctx.Rect(r.node)
}

// ScrollMetrics returns the element's scroll offsets and extents.
func (r *ElementRef) ScrollMetrics() (m changeset.ScrollMetrics, ok bool, err error) {
	if err := r.check(); err != nil {
		return m, false, err
	}
	return r.ctx.ScrollMetrics(r.node)
}

// Tabbable lists the elements inside this one that Tab reaches, in order.
func (r *ElementRef) Tabbable() ([]NodeID, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	return r.ctx.Tabbable(r.node)
}

// FocusFirstTabbable focuses the first tabbable element inside this one.
func (r *ElementRef) FocusFirstTabbable() (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.FocusFirstTabbable(r.node)
}

// Contains is Node.contains (inclusive) for another node.
func (r *ElementRef) Contains(n NodeID) (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.Contains(r.node, n)
}

// IsInert reports whether the element or an ancestor is inert.
func (r *ElementRef) IsInert() (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.ctx.IsInert(r.node)
}

// ---- keyed rows ------------------------------------------------------------------

// ErrDuplicateKey is returned by [Rows.Sync] when a key appears twice. An
// each block reports it, with the key and the two positions, to the context
// ([Context.Err] and [WithErrorHandler]) and keeps the rows it showed before,
// none at mount, until the list has distinct keys again.
var ErrDuplicateKey = errors.New("oneui: duplicate key in a keyed list")

// Rows, RowOps, NewRows and StableRows are for generated code: the generated
// each-block reconciliation is built on them, and hand-written components may
// use them the same way.

// RowOps are the callbacks of [Rows]. R is whatever the generated code keeps
// per row (its nodes, its child component).
type RowOps[K comparable, R any] struct {
	// Create builds the row for the key at position index and inserts its
	// nodes before the sibling before ([Append] for the end).
	Create func(index int, key K, before NodeID) R
	// Move moves the row's nodes before the sibling before ([Append] for the end).
	Move func(row R, before NodeID)
	// Remove removes the row's nodes and disposes what it holds.
	Remove func(row R)
	// First returns the row's first node, the anchor for the row before it.
	First func(row R) NodeID
}

// Rows reconciles a keyed list of rows with new keys using the fewest
// changes: rows whose key is gone are removed, new rows are created from the
// last to the first, and of the rows that stay only those outside the longest
// run already in order are moved. Rows are matched from both ends first, so
// what an update costs beyond comparing the keys follows what changed, not the
// length of the list.
type Rows[K comparable, R any] struct {
	ops  RowOps[K, R]
	end  NodeID
	keys []K
	rows []R
	// held is the set of keys, for telling a new row's key from that of a row
	// outside the changed stretch.
	held map[K]struct{}
}

// NewRows returns an empty list whose rows come before the node end (0 for
// the end of the parent).
func NewRows[K comparable, R any](ops RowOps[K, R], end NodeID) *Rows[K, R] {
	return &Rows[K, R]{ops: ops, end: end}
}

// Len returns the number of rows.
func (r *Rows[K, R]) Len() int { return len(r.rows) }

// Row returns the row at position i.
func (r *Rows[K, R]) Row(i int) R { return r.rows[i] }

// Sync makes the rows match keys. A duplicate key returns [ErrDuplicateKey]
// and changes nothing.
func (r *Rows[K, R]) Sync(keys []K) error {
	// head and tail are the rows at the start and at the end that keep their
	// keys; only the stretch between is reconciled.
	head, most := 0, min(len(keys), len(r.keys))
	for head < most && keys[head] == r.keys[head] {
		head++
	}
	if head == len(keys) && head == len(r.keys) {
		return nil
	}
	tail := 0
	for tail < most-head && keys[len(keys)-1-tail] == r.keys[len(r.keys)-1-tail] {
		tail++
	}
	fresh, stale := keys[head:len(keys)-tail], r.keys[head:len(r.keys)-tail]

	was := make(map[K]int, len(stale))
	for i, k := range stale {
		was[k] = i
	}
	is := make(map[K]int, len(fresh))
	for i, k := range fresh {
		if j, dup := is[k]; dup {
			return duplicateKey(j+head, i+head, k)
		}
		is[k] = i
		if _, moved := was[k]; !moved {
			if _, held := r.held[k]; held {
				// The key belongs to a row at one of the ends.
				for j, x := range keys {
					if x == k && j != i+head {
						return duplicateKey(min(i+head, j), max(i+head, j), k)
					}
				}
			}
		}
	}
	for i, k := range stale {
		if _, ok := is[k]; !ok {
			r.ops.Remove(r.rows[head+i])
			delete(r.held, k)
		}
	}
	// Old positions of the new keys, in new order (-1 for new rows).
	old := make([]int, len(fresh))
	for i, k := range fresh {
		if j, ok := was[k]; ok {
			old[i] = j
		} else {
			old[i] = -1
		}
	}
	stable := StableRows(old)
	rows := make([]R, len(fresh))
	anchor := r.end
	if tail > 0 {
		anchor = r.ops.First(r.rows[len(r.rows)-tail])
	}
	if r.held == nil {
		r.held = make(map[K]struct{}, len(keys))
	}
	for i := len(fresh) - 1; i >= 0; i-- {
		if old[i] < 0 {
			rows[i] = r.ops.Create(head+i, fresh[i], anchor)
			r.held[fresh[i]] = struct{}{}
		} else {
			rows[i] = r.rows[head+old[i]]
			if !stable[i] {
				r.ops.Move(rows[i], anchor)
			}
		}
		anchor = r.ops.First(rows[i])
	}
	r.rows = slices.Replace(r.rows, head, len(r.rows)-tail, rows...)
	r.keys = slices.Replace(r.keys, head, len(r.keys)-tail, fresh...)
	return nil
}

func duplicateKey[K comparable](i, j int, k K) error {
	return fmt.Errorf("%w: rows %d and %d both have the key %v", ErrDuplicateKey, i, j, k)
}

// Clear removes every row.
func (r *Rows[K, R]) Clear() {
	for _, row := range r.rows {
		r.ops.Remove(row)
	}
	r.keys, r.rows, r.held = nil, nil, nil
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

// RowItem is implemented by the element type T of an each block's list
// (`[]T`) when its rows can tell whether they need to be read again. The method
// may be declared on T or on *T, and is found by its name and signature,
// `Same(previous T) bool`. It says "the same for everything a template reads",
// which is weaker than equality, so it is not called Equal. A list of pointers
// has no such method (a pointer type has no methods of its own), so its rows
// are always read again. A list of plain value
// types (numbers, strings, booleans and arrays or structs of them) skips the
// rows whose item did not change on its own. An item that holds a pointer,
// slice, map or interface can change behind an unchanged value, so by default
// every row of such a list is read again on each update, which costs time on
// a long list. When the item type has a Same method, a row whose item has not
// changed and whose index is the same keeps its row bindings as they are:
// only bindings that also read component state still run, when that state
// changes.
//
// Same reports whether the item is, for everything a template reads from it,
// the same as previous, the item the row showed at the last update. It runs
// on the context's goroutine and must be cheap and free of side effects. It
// must return false when in doubt: a wrong true leaves a row showing old
// values. For a pointer item, previous is the same pointer the row held, so
// Same cannot see a change made through it unless the item keeps a version
// number the row's last render can be compared with.
type RowItem[T any] interface {
	Same(previous T) bool
}

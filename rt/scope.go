// Package rt is the support library that code written by `oneui generate`
// calls. It is for generated code only: it is public because generated files
// live in your package, but it is outside the compatibility promise of the
// module. Its shape follows what the generator needs, it is versioned together
// with the generator ([RuntimeVersion]), and a minor release may change it.
// Regenerate (go generate) after upgrading; a generated file built against a
// runtime of another version stops at start-up with an error that says so.
// Nothing here is meant to be called from application code.
//
// A [Scope] is a region of a component's UI with its own bindings: the
// component's top level, each branch of an if block, each row of an each
// block, the content a parent passes into a slot. A binding reads the
// component's state, remembers the text, bool or string it last wrote, and
// writes only when that changes. State changes name the bindings to run by a
// bit mask, so an update touches only the nodes bound to what changed.
//
// Everything here runs on the goroutine that owns the [oneui.Context].
package rt

import (
	"fmt"
	"reflect"
	"slices"

	"recursiveai.org/go/oneui"
)

// RuntimeVersion is the version of the contract between generated code and
// this package. The generator writes it into every generated file and the
// file checks it with [Require] when the program starts.
const RuntimeVersion = 1

// Require stops the program with a clear message when a generated file was
// written for another runtime version than the one linked in. file names the
// generated file. Generated files call it from init.
func Require(version int, file string) {
	if version != RuntimeVersion {
		panic(fmt.Sprintf("oneui: %s was generated for runtime version %d but this program links version %d; run go generate again", file, version, RuntimeVersion))
	}
}

// Update runs the update scope of a generated component: it is the body of
// every generated Update. c is the component (any value with the Runtime
// method of [oneui.Base]). It panics with a message naming the component when
// its runtime slot does not hold the scope its Build stored, which happens
// when application code overwrote it with SetRuntime.
func Update(c interface{ Runtime() any }, dirty uint64) {
	s, ok := c.Runtime().(*Scope)
	if !ok {
		panic(fmt.Sprintf("oneui: component %T has no update scope: Update ran before Build, or SetRuntime replaced the value generated code keeps there", c))
	}
	s.Run(dirty)
}

// RowBit is the pseudo state bit set while a row of an each block runs after
// its item or index may have changed. A binding that reads a row variable
// includes it in its mask. State fields use bits 0 to 62.
const RowBit uint64 = 1 << 63

type bind struct {
	mask   uint64
	always bool
	r      runner
}

// runner is what a binding runs. The typed bindings of this package implement
// it on one struct that holds their state, so a binding costs one allocation
// where a closure over several variables costs two.
type runner interface{ run() }

// funcRun lets a plain function be a runner; a func value fits an interface
// without allocating.
type funcRun func()

func (f funcRun) run() { f() }

// extent is anything that can list the top-level nodes it currently owns, in
// document order: a scope, an if block, an each block.
type extent interface {
	Nodes() []oneui.NodeID
	// first returns the first top-level node without building the list.
	first() (oneui.NodeID, bool)
}

type entry struct {
	node oneui.NodeID
	ext  extent
}

// SlotFill builds the content a parent passes into a slot. It creates the
// nodes in parent before the sibling before, in a scope of the declaring
// component, and returns that scope.
type SlotFill func(parent, before oneui.NodeID) *Scope

// Slots maps slot names to their content; the default slot is "".
type Slots map[string]SlotFill

// SetSlots stores the slot content a parent passes to a child component. Call
// it before the child is mounted.
func SetSlots(child interface{ SetRuntime(any) }, slots Slots) { child.SetRuntime(slots) }

// aggregate is what the bindings under the rows of one each block read: the
// union of their masks, so that a change none of them reads does not walk the
// rows. It only grows.
type aggregate struct {
	mask   uint64
	always bool
	up     *aggregate // of an enclosing each block
}

// Scope is a region of the UI with its own bindings. Create the root scope of
// a component with [NewScope] in its Build.
type Scope struct {
	// Ctx is the context the component is mounted in.
	Ctx *oneui.Context
	// Owner is the component the scope belongs to.
	Owner *oneui.Base

	root     *Scope
	parent   *Scope
	epoch    uint64 // on the root: the number of the current update round
	dirty    uint64 // on the root: the mask of the current update round
	stamp    uint64 // the round this scope last ran in
	binds    []bind
	subs     []*Scope
	ents     []entry
	comps    []oneui.Component
	cleanups []func()
	slots    Slots
	loose    []oneui.NodeID // anchors of blocks that are not at the top of the scope
	dead     bool
	// classes adds a caller's classes to the element it was forwarded to.
	classes func(*ClassSet)
	// agg collects what the bindings of this scope read, for the rows of an
	// enclosing each block; gate is set on the scope that holds those rows.
	agg, gate *aggregate
	// running counts the run calls walking subs. While it is not zero a disposed sub scope leaves a
	// nil behind (holes) so that the walk needs no copy of the slice; the last walk compacts it.
	running int32
	holes   bool

	// Room for what a typical nested scope (one row of a list) holds, so that
	// building it does not grow these slices one append at a time.
	bindBuf [4]bind
	entBuf  [1]entry
}

// NewScope returns the root scope of a component that is being built, stores
// it with the component and arranges for it to be torn down when the
// component is unmounted. Slot content a parent stored with [SetSlots] is
// picked up here.
func NewScope(ctx *oneui.Context, owner *oneui.Base) *Scope {
	s := &Scope{Ctx: ctx, Owner: owner}
	s.root = s
	if sl, ok := owner.Runtime().(Slots); ok {
		s.slots = sl
	}
	owner.SetRuntime(s)
	owner.AtDispose(s.Dispose)
	return s
}

// ScopeOf returns the root scope of a mounted generated component, or nil.
func ScopeOf(c oneui.Component) *Scope {
	if a, ok := c.(interface{ Runtime() any }); ok {
		s, _ := a.Runtime().(*Scope)
		return s
	}
	return nil
}

// Sub returns a nested scope, run and torn down with s.
func (s *Scope) Sub() *Scope {
	ns := new(Scope)
	s.initSub(ns)
	return ns
}

// initSub makes ns a nested scope of s. ns may be part of a larger allocation.
func (s *Scope) initSub(ns *Scope) {
	*ns = Scope{Ctx: s.Ctx, Owner: s.Owner, root: s.root, parent: s, slots: s.slots, stamp: s.root.epoch, agg: s.agg}
	ns.binds = ns.bindBuf[:0]
	ns.ents = ns.entBuf[:0]
	s.subs = append(s.subs, ns)
}

// Run brings the bindings whose mask intersects dirty up to date, then those
// of the nested scopes. It is the body of a generated Update.
func (s *Scope) Run(dirty uint64) {
	s.root.epoch++
	s.root.dirty = dirty
	s.run(dirty)
}

func (s *Scope) run(dirty uint64) {
	s.stamp = s.root.epoch
	if s.gate != nil && !s.gate.reads(dirty) {
		return
	}
	for i := 0; i < len(s.binds); i++ {
		if b := &s.binds[i]; b.always || b.mask&dirty != 0 {
			b.r.run()
		}
	}
	if len(s.subs) == 0 {
		return
	}
	// Scopes added while this walk runs have just been built from the current state, so the
	// bound is taken now; a binding may also dispose s, which empties the slice.
	s.running++
	for i, n := 0, len(s.subs); i < n && i < len(s.subs); i++ {
		if sub := s.subs[i]; sub != nil && !sub.dead && sub.stamp != s.root.epoch {
			sub.run(dirty)
		}
	}
	s.running--
	if s.running == 0 && s.holes {
		s.holes = false
		s.subs = slices.DeleteFunc(s.subs, func(x *Scope) bool { return x == nil })
	}
}

func (a *aggregate) reads(dirty uint64) bool { return a.always || a.mask&dirty != 0 }

func (s *Scope) note(mask uint64, always bool) {
	for a := s.agg; a != nil; a = a.up {
		a.mask |= mask
		a.always = a.always || always
	}
}

// Bind registers fn to run whenever a state bit in mask is dirty, or on every
// update when always is true, and runs it once now.
func (s *Scope) Bind(mask uint64, always bool, fn func()) {
	s.addRunner(mask, always, funcRun(fn))
	fn()
}

// Watch registers fn like Bind, without running it now.
func (s *Scope) Watch(mask uint64, always bool, fn func()) {
	s.add(mask, always, fn)
}

func (s *Scope) add(mask uint64, always bool, fn func()) {
	s.addRunner(mask, always, funcRun(fn))
}

func (s *Scope) addRunner(mask uint64, always bool, r runner) {
	s.note(mask, always)
	s.binds = append(s.binds, bind{mask, always, r})
}

// Place inserts a top-level node of the scope. Nodes that are not at the top
// of a scope are inserted with Context.Insert.
func (s *Scope) Place(parent, n, before oneui.NodeID) {
	s.Ctx.Insert(parent, n, before)
	s.ents = append(s.ents, entry{node: n})
}

// Keep records a node that is already in the document as a top-level node of the scope, so that
// unmounting the scope removes it. Template reload uses it for elements it carries over.
func (s *Scope) Keep(n oneui.NodeID) { s.ents = append(s.ents, entry{node: n}) }

// placeExt records a block that owns top-level nodes of the scope.
func (s *Scope) placeExt(e extent) { s.ents = append(s.ents, entry{ext: e}) }

// Nodes lists the top-level nodes the scope owns now, in order.
func (s *Scope) Nodes() []oneui.NodeID {
	var out []oneui.NodeID
	for _, e := range s.ents {
		if e.ext != nil {
			out = append(out, e.ext.Nodes()...)
		} else {
			out = append(out, e.node)
		}
	}
	return out
}

// first returns the first top-level node the scope owns, if any. It is Nodes()[0]
// without the allocation: the each block asks for it once per row on every update.
func (s *Scope) first() (oneui.NodeID, bool) {
	for _, e := range s.ents {
		if e.ext == nil {
			return e.node, true
		}
		if n, ok := e.ext.first(); ok {
			return n, true
		}
	}
	return 0, false
}

// OnDispose registers fn to run when the scope is disposed, with its other cleanups, last registered
// first. Template reload uses it for the subscriptions it makes by reflection.
func (s *Scope) OnDispose(fn func()) { s.cleanups = append(s.cleanups, fn) }

// Disposed reports whether the scope has been disposed.
func (s *Scope) Disposed() bool { return s.dead }

// Dispose unmounts the child components of the scope, runs its cleanups and
// removes its top-level nodes. It is safe to call more than once.
func (s *Scope) Dispose() { s.DisposeKeeping(nil) }

// DisposeKeeping is Dispose, except that top-level nodes for which keep reports true stay in the
// document. Template reload uses it to carry the nodes of unchanged elements, with their typed text,
// focus and scroll position, into the rebuilt tree.
func (s *Scope) DisposeKeeping(keep func(oneui.NodeID) bool) {
	if s.dead {
		return
	}
	s.dead = true
	// s is dead, so the sub scopes do not take themselves out of the slice one by one.
	for len(s.subs) > 0 {
		sub := s.subs[len(s.subs)-1]
		s.subs = s.subs[:len(s.subs)-1]
		if sub != nil {
			sub.DisposeKeeping(keep)
		}
	}
	s.subs = nil
	for i := len(s.comps) - 1; i >= 0; i-- {
		if err := s.Owner.Unmount(s.comps[i]); err != nil {
			s.Ctx.Report(err)
		}
	}
	s.comps = nil
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		s.cleanups[i]()
	}
	s.cleanups = nil
	for _, e := range s.ents {
		if e.ext == nil && (keep == nil || !keep(e.node)) {
			s.Ctx.Remove(e.node)
		}
	}
	s.ents = nil
	if keep != nil {
		// Reload mode: the elements around the block stay, so its anchor must not.
		for _, n := range s.loose {
			s.Ctx.Remove(n)
		}
	}
	s.loose = nil
	if p := s.parent; p != nil && !p.dead {
		if i := slices.Index(p.subs, s); i >= 0 {
			if p.running > 0 {
				p.subs[i], p.holes = nil, true
			} else {
				p.subs = slices.Delete(p.subs, i, i+1)
			}
		}
	}
}

// Components lists the child components mounted in the scope and its nested scopes, in order.
func (s *Scope) Components() []oneui.Component {
	out := append([]oneui.Component(nil), s.comps...)
	for _, sub := range s.subs {
		if sub != nil {
			out = append(out, sub.Components()...)
		}
	}
	return out
}

// ---- child components and slots -----------------------------------------------------------

// Mount mounts a child component into parent before the sibling before. top
// says the component is at the top of the scope.
func (s *Scope) Mount(parent oneui.NodeID, child oneui.Component, before oneui.NodeID, top bool) {
	if err := s.Owner.Mount(parent, child, before); err != nil {
		s.Ctx.Report(err)
		return
	}
	s.comps = append(s.comps, child)
	if top {
		s.ents = append(s.ents, entry{ext: compExtent{child}})
	}
}

type compExtent struct{ c oneui.Component }

func (e compExtent) first() (oneui.NodeID, bool) {
	if cs := ScopeOf(e.c); cs != nil {
		return cs.first()
	}
	return 0, false
}

func (e compExtent) Nodes() []oneui.NodeID {
	if cs := ScopeOf(e.c); cs != nil {
		return cs.Nodes()
	}
	return nil
}

// Slot renders the content a parent passed for the named slot, or fallback
// when there is none. top says the slot is at the top of the scope.
func (s *Scope) Slot(name string, parent, before oneui.NodeID, top bool, fallback func()) {
	fill, ok := s.slots[name]
	if !ok {
		fallback()
		return
	}
	ss := fill(parent, before)
	if ss == nil {
		return
	}
	s.cleanups = append(s.cleanups, ss.Dispose)
	if top {
		s.ents = append(s.ents, entry{ext: ss})
	}
}

// ---- forwarded attributes -------------------------------------------------------------------

// ForwardSlot is the reserved slot name under which a caller passes what it wrote on a component
// tag for the component's forward-attrs element.
const ForwardSlot = "\x00forward"

// ForwardStyle is the reserved slot name that marks an inline style property the caller sets.
func ForwardStyle(prop string) string { return "\x00style:" + prop }

// Forward applies the caller's attributes to n, the forward-attrs element of s,
// whose classes are in cs. Their bindings live in a scope of the caller, disposed
// with s.
func (s *Scope) Forward(n oneui.NodeID, cs *ClassSet) {
	if fill := s.slots[ForwardSlot]; fill != nil {
		fs := fill(n, 0)
		if fs.classes != nil {
			fs.classes(cs)
		}
		s.cleanups = append(s.cleanups, fs.Dispose)
	}
}

// ForwardAttr is the reserved slot name that marks an attribute the caller writes,
// "value" and "checked" included.
func ForwardAttr(name string) string { return "\x00attr:" + name }

// Forwards reports whether the caller writes the inline style property prop. A
// name the caller writes is the caller's for as long as the element lives: the
// component writes nothing under it.
func (s *Scope) Forwards(prop string) bool {
	_, ok := s.slots[ForwardStyle(prop)]
	return ok
}

// ForwardsAttr is [Scope.Forwards] for an attribute name.
func (s *Scope) ForwardsAttr(name string) bool {
	_, ok := s.slots[ForwardAttr(name)]
	return ok
}

// ---- if blocks ------------------------------------------------------------------------------

type ifBlock struct {
	s        *Scope
	parent   oneui.NodeID
	anchor   oneui.NodeID
	branches []func(*Scope, oneui.NodeID, oneui.NodeID)
	cur      int
	sub      *Scope
}

func (b *ifBlock) Nodes() []oneui.NodeID {
	if b.sub != nil {
		return b.sub.Nodes()
	}
	return nil
}

func (b *ifBlock) first() (oneui.NodeID, bool) {
	if b.sub != nil {
		return b.sub.first()
	}
	return 0, false
}

func (b *ifBlock) show(i int) {
	if i == b.cur {
		return
	}
	if b.sub != nil {
		b.sub.Dispose()
		b.sub = nil
	}
	b.cur = i
	if i >= 0 && i < len(b.branches) {
		b.sub = b.s.Sub()
		b.branches[i](b.sub, b.parent, b.anchor)
	}
}

// If builds a conditional block at the current position. pick returns the
// index of the branch to show, or -1 for none; it is re-evaluated when a bit
// of mask is dirty. A branch builds its nodes into the parent it is given
// before the sibling it is given, placing its top-level nodes with its scope.
// An empty text node marks the end of the block.
func If(s *Scope, parent, before oneui.NodeID, top bool, mask uint64, always bool, pick func() int, branches ...func(*Scope, oneui.NodeID, oneui.NodeID)) {
	anchor := s.Ctx.CreateText("")
	b := &ifBlock{s: s, parent: parent, anchor: anchor, branches: branches, cur: -1}
	if top {
		s.placeExt(b)
		s.Place(parent, anchor, before)
	} else {
		s.Ctx.Insert(parent, anchor, before)
		s.loose = append(s.loose, anchor)
	}
	s.Bind(mask, always, func() { b.show(pick()) })
}

// ---- each blocks ----------------------------------------------------------------------------

// Row is one row of an each block: the current item and index, and the scope
// holding the row's nodes and bindings. A row's Item and Index are updated in
// place when the list changes, so closures that read them see current values.
type Row[T any] struct {
	Item  T
	Index int
	Scope *Scope
}

type rowCell[T any] struct {
	row   Row[T]
	scope Scope
}

type eachBlock[K comparable, T any] struct {
	// plain is true when T is a value type that == can compare without a
	// panic and without hiding a change made behind a pointer: a row whose
	// item and index are equal to last time's can skip its row bindings.
	plain bool
	// same is set when T or *T implements oneui.RowItem[T]: the item decides whether a row can be
	// skipped. It is called on cur, a copy of the new item kept here so that no call boxes a value.
	same   oneui.RowItem[T]
	cur    T
	keys   []K    // reused between updates
	holder *Scope // the parent of the row scopes
	s      *Scope
	parent oneui.NodeID
	end    oneui.NodeID
	rows   *oneui.Rows[K, *Row[T]]
	items  []T
	build  func(*Scope, *Row[T], oneui.NodeID, oneui.NodeID)
}

func (e *eachBlock[K, T]) first() (oneui.NodeID, bool) {
	for i := 0; i < e.rows.Len(); i++ {
		if n, ok := e.rows.Row(i).Scope.first(); ok {
			return n, true
		}
	}
	return 0, false
}

func (e *eachBlock[K, T]) Nodes() []oneui.NodeID {
	var out []oneui.NodeID
	for i := 0; i < e.rows.Len(); i++ {
		out = append(out, e.rows.Row(i).Scope.Nodes()...)
	}
	return out
}

// Each builds a keyed list at the current position. items returns the list
// and key the key of an item; rows keep their nodes while their key stays and
// only rows outside the longest already-ordered run are moved. The list is
// re-read when a bit of mask is dirty. build creates one row's nodes into the
// parent before the sibling it is given. An empty text node marks the end of
// the block.
func Each[K comparable, T any](s *Scope, parent, before oneui.NodeID, top bool, mask uint64, always bool,
	items func() []T, key func(T, int) K, build func(*Scope, *Row[T], oneui.NodeID, oneui.NodeID)) {
	end := s.Ctx.CreateText("")
	e := &eachBlock[K, T]{s: s, parent: parent, end: end, build: build, plain: plainValue(reflect.TypeFor[T]())}
	if same, ok := any(&e.cur).(oneui.RowItem[T]); ok { // *T has the methods of T and its own
		e.same = same
	}
	ctx := s.Ctx
	e.holder = s.Sub()
	e.holder.gate = &aggregate{up: s.agg}
	e.holder.agg = e.holder.gate
	e.rows = oneui.NewRows(oneui.RowOps[K, *Row[T]]{
		Create: func(index int, k K, before oneui.NodeID) *Row[T] {
			// The row and its scope are one allocation.
			cell := &rowCell[T]{}
			row := &cell.row
			row.Item, row.Index = e.items[index], index
			e.holder.initSub(&cell.scope)
			row.Scope = &cell.scope
			build(row.Scope, row, parent, before)
			if len(row.Scope.Nodes()) == 0 {
				row.Scope.Place(parent, ctx.CreateText(""), before)
			}
			return row
		},
		Move: func(row *Row[T], before oneui.NodeID) {
			for _, n := range row.Scope.Nodes() {
				ctx.Move(parent, n, before)
			}
		},
		Remove: func(row *Row[T]) { row.Scope.Dispose() },
		First: func(row *Row[T]) oneui.NodeID {
			n, _ := row.Scope.first()
			return n
		},
	}, end)
	if top {
		s.placeExt(e)
		s.Place(parent, end, before)
	} else {
		ctx.Insert(parent, end, before)
		s.loose = append(s.loose, end)
	}
	s.Bind(mask, always, func() { e.sync(items(), key) })
}

func (e *eachBlock[K, T]) sync(items []T, key func(T, int) K) {
	keys := e.keys[:0]
	for i, it := range items {
		keys = append(keys, key(it, i))
	}
	e.keys = keys
	e.items = items
	if err := e.rows.Sync(keys); err != nil {
		e.s.Ctx.Report(err)
		return
	}
	dirty := e.s.curDirty()
	for i := 0; i < e.rows.Len(); i++ {
		row := e.rows.Row(i)
		// A row whose item and index are unchanged has nothing to re-read from
		// them, so only its bindings on component state can have work; the
		// mask test inside run leaves the others alone.
		if row.Index == i && e.unchanged(&row.Item, &items[i]) {
			if !e.holder.gate.reads(dirty) {
				row.Scope.stamp = row.Scope.root.epoch
				continue
			}
			row.Scope.run(dirty)
			continue
		}
		row.Item, row.Index = items[i], i
		row.Scope.run(dirty | RowBit)
	}
}

// unchanged reports whether a row showing old can keep its row bindings
// when the list now holds cur at the same index.
func (e *eachBlock[K, T]) unchanged(old, cur *T) bool {
	switch {
	case e.plain:
		return any(*old) == any(*cur)
	case e.same != nil:
		e.cur = *cur
		return e.same.Same(*old)
	}
	return false
}

// plainValue reports whether values of type t are compared by value: numbers,
// strings, booleans and arrays and structs of them. Pointers, interfaces,
// slices and maps are not: an item that holds one can change without the
// item comparing different.
func plainValue(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128:
		return true
	case reflect.Array:
		return plainValue(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if !plainValue(t.Field(i).Type) {
				return false
			}
		}
		return true
	}
	return false
}

// curDirty is the mask the innermost running update was started with.
func (s *Scope) curDirty() uint64 { return s.root.dirty }

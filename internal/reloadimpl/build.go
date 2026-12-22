package reloadimpl

import (
	"reflect"
	"strconv"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/compiler"
	"recursiveai.org/go/oneui/rt"
)

const svgNS = "http://www.w3.org/2000/svg"

// instance is one mounted component built from a reloadable template.
type instance struct {
	def    *compDef
	c      oneui.Component
	rv     reflect.Value // *Struct
	base   *oneui.Base
	ctx    *oneui.Context
	slots  rt.Slots
	scope  *rt.Scope
	parent oneui.NodeID
	before oneui.NodeID
	skel   []*sk
}

// sk records a node the interpreter made for a static part of the template, so that a reload can
// carry unchanged elements over.
type sk struct {
	node oneui.NodeID
	idx  int // position of the item in its block
	el   *compiler.Elem
	text bool
	kids []*sk
}

// reuse is the plan for carrying an old element into the rebuilt tree.
type reuse struct {
	old  *sk
	kids map[int]*reuse
}

// Build creates the nodes of component c from the template of the component called name. Generated
// code calls it from Build in programs built with the oneui_reload tag.
func Build(c oneui.Component, name string, parent, before oneui.NodeID) {
	rv := reflect.ValueOf(c)
	base, _ := rv.Elem().FieldByName("Base").Addr().Interface().(*oneui.Base)
	in := &instance{c: c, rv: rv, base: base, ctx: base.Context(), parent: parent, before: before}
	d, err := defOf(c, name)
	if err != nil {
		in.ctx.Report(err)
		return
	}
	in.def = d
	in.slots, _ = base.Runtime().(rt.Slots)
	d.live = append(d.live, in)
	base.AtDispose(func() {
		for i, x := range d.live {
			if x == in {
				d.live = append(d.live[:i], d.live[i+1:]...)
				break
			}
		}
	})
	in.guard(func() { in.build(nil) })
}

// Update brings the nodes of c bound to the state in dirty up to date.
func Update(c oneui.Component, dirty uint64) {
	if s := rt.ScopeOf(c); s != nil {
		s.Run(dirty)
	}
}

func (in *instance) build(plan map[int]*reuse) {
	d := in.def
	if in.slots != nil {
		in.base.SetRuntime(in.slots)
	}
	s := rt.NewScope(in.ctx, in.base)
	in.scope = s
	if id, css := d.comp.Scope(); css != "" {
		in.ctx.AddStyleSheet("oneui-"+id, css)
	}
	e := &env{in: in}
	in.skel = in.block(d.ir, s, e, in.parent, in.before, true, plan)
}

// rebuild shows the component's current template in place of what it built before.
func (in *instance) rebuild() {
	in.guard(func() {
		plan := planReuse(in.def.ir, in.skel)
		top := map[oneui.NodeID]bool{}
		for _, r := range plan {
			top[r.old.node] = true
		}
		// A reference must not keep pointing at a node the new template drops.
		for _, k := range allEls(in.skel) {
			if k.el != nil && k.el.Ref != nil {
				if r, ok := in.rv.Elem().FieldByName(k.el.Ref.Name).Addr().Interface().(*oneui.ElementRef); ok {
					r.Unbind()
				}
			}
		}
		in.scope.DisposeKeeping(func(n oneui.NodeID) bool { return top[n] })
		for _, r := range plan {
			in.prepare(r)
		}
		in.build(plan)
	})
}

func allEls(ks []*sk) []*sk {
	var out []*sk
	for _, k := range ks {
		out = append(out, k)
		out = append(out, allEls(k.kids)...)
	}
	return out
}

// planReuse pairs elements of the new template with elements of the old build that sit at the same
// place and have the same tag, all the way down static chains of elements.
func planReuse(b compiler.Block, old []*sk) map[int]*reuse {
	plan := map[int]*reuse{}
	for i, it := range b {
		el, ok := it.(*compiler.Elem)
		if !ok {
			continue
		}
		for _, k := range old {
			if k.idx == i && k.el != nil && k.el.Tag == el.Tag && k.el.SVG == el.SVG {
				plan[i] = &reuse{old: k, kids: planReuse(el.Children, k.kids)}
				break
			}
		}
	}
	return plan
}

// prepare strips an element that is being carried over to a bare node: its old attributes, class
// toggles and style properties go, and so does every old child that is not carried over too. What
// the user did to the node (typed text, focus, scroll position) is not touched.
func (in *instance) prepare(r *reuse) {
	ctx, n, el := in.ctx, r.old.node, r.old.el
	for _, a := range el.Attrs {
		if a.Name == "style" && a.Parts == nil {
			for _, d := range compiler.ParseStaticStyle(a.Static) {
				ctx.RemoveStyle(n, d[0])
			}
			continue
		}
		ctx.RemoveAttribute(n, a.Name)
	}
	for _, c := range el.Classes {
		ctx.SetClass(n, c.Name, false)
	}
	for _, s := range el.Styles {
		ctx.RemoveStyle(n, s.Prop)
	}
	carried := map[*sk]bool{}
	for _, k := range r.kids {
		carried[k.old] = true
		in.prepare(k)
	}
	for _, k := range r.old.kids {
		if !carried[k] {
			ctx.Remove(k.node)
		}
	}
}

// ---- building items ------------------------------------------------------------------------

func maskOf(xs ...*compiler.Expr) (uint64, bool) {
	var deps uint64
	rows, always := false, false
	for _, x := range xs {
		if x == nil {
			continue
		}
		deps |= x.Deps
		rows = rows || len(x.Rows) > 0
		always = always || x.Other
	}
	if rows {
		deps |= rt.RowBit
	}
	return deps, always
}

func partsMask(ps []compiler.IPart) (uint64, bool) {
	var xs []*compiler.Expr
	for _, p := range ps {
		xs = append(xs, p.Expr)
	}
	return maskOf(xs...)
}

func (e *env) parts(ps []compiler.IPart) string {
	var out string
	for _, p := range ps {
		if p.Expr != nil {
			out += e.str(p.Expr)
		} else {
			out += p.Lit
		}
	}
	return out
}

// block builds items into parent before the sibling before. top says they are at the top of s.
// plan carries elements over from an earlier build.
func (in *instance) block(items compiler.Block, s *rt.Scope, e *env, parent, before oneui.NodeID, top bool, plan map[int]*reuse) []*sk {
	ctx := in.ctx
	var made []*sk
	// An item goes before the next carried-over element, which is already in the document, or else
	// before the block's own end.
	beforeOf := func(i int) oneui.NodeID {
		for j := i + 1; j < len(items); j++ {
			if r, ok := plan[j]; ok {
				return r.old.node
			}
		}
		return before
	}
	place := func(n, b oneui.NodeID) {
		if top {
			s.Place(parent, n, b)
		} else {
			ctx.Insert(parent, n, b)
		}
	}
	lastOld := -1
	for i, it := range items {
		b := beforeOf(i)
		switch it := it.(type) {
		case compiler.StaticText:
			n := ctx.CreateText(it.Text)
			place(n, b)
			made = append(made, &sk{node: n, idx: i, text: true})
		case *compiler.BoundText:
			mask, always := partsMask(it.Parts)
			n := rt.Text(s, mask, always, func() string { return e.parts(it.Parts) })
			place(n, b)
			made = append(made, &sk{node: n, idx: i, text: true})
		case *compiler.Elem:
			r := plan[i]
			var n oneui.NodeID
			if r != nil {
				n = r.old.node
				// A carried-over element that moved relative to the others is moved in the document.
				if pos := indexOfOld(r.old); pos < lastOld {
					ctx.Move(parent, n, b)
				} else {
					lastOld = pos
				}
				if top {
					s.Keep(n)
				}
				if it.Forward {
					// Its classes are added one by one, so those the edit removed would stay.
					ctx.RemoveAttribute(n, "class")
				}
			} else {
				if it.SVG {
					n = ctx.CreateElementNS(svgNS, it.Tag)
				} else {
					n = ctx.CreateElement(it.Tag)
				}
			}
			var kr map[int]*reuse
			if r != nil {
				kr = r.kids
			}
			k := &sk{node: n, idx: i, el: it}
			k.kids = in.elem(it, n, s, e, kr)
			if r == nil {
				place(n, b)
			}
			made = append(made, k)
		case *compiler.If:
			in.ifBlock(it, s, e, parent, b, top)
		case *compiler.Each:
			in.eachBlock(it, s, e, parent, b, top)
		case *compiler.Child:
			in.child(it, s, e, parent, b, top)
		case *compiler.Global:
			target := oneui.WindowNode
			if it.Document {
				target = oneui.DocumentNode
			}
			for _, l := range it.Listen {
				in.listener(l, target, s, e)
			}
		case *compiler.Slot:
			fb := it.Fallback
			s.Slot(it.Name, parent, b, top, func() { in.block(fb, s, e, parent, b, top, nil) })
		}
	}
	return made
}

// oldPos remembers the order of carried-over nodes: the index among the old siblings.
func indexOfOld(k *sk) int { return k.idx }

// elem fills in an element's attributes, bindings and children, and returns its child records.
func (in *instance) elem(el *compiler.Elem, n oneui.NodeID, s *rt.Scope, e *env, kr map[int]*reuse) []*sk {
	ctx := in.ctx
	ctx.NoteSource(n, oneui.SourceLocation{File: in.def.file, Line: el.Pos.Line, Col: el.Pos.Col})
	if el.Scoped {
		id, _ := in.def.comp.Scope()
		ctx.SetAttribute(n, "data-oui-"+id, "")
	}
	var cls *rt.ClassSet
	if el.Forward {
		cls = s.Classes(n)
	}
	in.attributes(el, n, s, e, cls)
	if el.Proxy != nil {
		in.proxy(el, n, s, e)
	}
	if el.Forward {
		s.Forward(n, cls)
	}
	if el.Ref != nil {
		if r, ok := in.rv.Elem().FieldByName(el.Ref.Name).Addr().Interface().(*oneui.ElementRef); ok {
			rt.Ref(s, r, n)
		}
	}
	if el.RefExpr != nil {
		// The item is a pointer, so the field is addressable.
		if v := e.expr(el.RefExpr); v.CanAddr() {
			if r, ok := v.Addr().Interface().(*oneui.ElementRef); ok {
				rt.Ref(s, r, n)
			}
		}
	}
	return in.block(el.Children, s, e, n, 0, false, kr)
}

// attributes applies the attributes, classes, styles, listeners and bindings of el to n. cls is
// set for the component's forward-attrs element: classes go into it, and what a caller writes is
// left to the caller.
func (in *instance) attributes(el *compiler.Elem, n oneui.NodeID, s *rt.Scope, e *env, cls *rt.ClassSet) {
	ctx := in.ctx
	owned := func(name string) bool { return cls != nil && s.ForwardsAttr(name) }
	styled := func(prop string) bool { return cls != nil && s.Forwards(prop) }
	for _, a := range el.Attrs {
		a := a
		if cls != nil && a.Name == "class" {
			classSource(cls, s, e, a)
			continue
		}
		if a.Name != "style" && owned(a.Name) {
			continue
		}
		if a.Name == "style" && a.Parts == nil {
			for _, d := range compiler.ParseStaticStyle(a.Static) {
				if !styled(d[0]) {
					ctx.SetStyle(n, d[0], d[1])
				}
			}
			continue
		}
		if a.Parts == nil {
			ctx.SetAttribute(n, a.Name, a.Static)
			continue
		}
		mask, always := partsMask(a.Parts)
		switch {
		case a.Bool:
			x := a.Parts[0].Expr
			rt.BoolAttr(s, n, a.Name, mask, always, func() bool { return e.boolean(x) })
		case len(a.Parts) == 1 && a.Parts[0].Expr != nil && a.Parts[0].Expr.Type != nil && a.Parts[0].Expr.Type.Kind == compiler.KString:
			rt.AttrOpt(s, n, a.Name, mask, always, func() string { return e.parts(a.Parts) })
		default:
			rt.Attr(s, n, a.Name, mask, always, func() string { return e.parts(a.Parts) })
		}
	}
	for _, tp := range el.TProps {
		in.typedProp(tp, n, s, e)
	}
	for _, c := range el.Classes {
		c := c
		mask, always := maskOf(c.Cond)
		if cls != nil {
			cls.Toggle(s, c.Name, mask, always, func() bool { return e.boolean(c.Cond) })
			continue
		}
		rt.Class(s, n, c.Name, mask, always, func() bool { return e.boolean(c.Cond) })
	}
	for _, st := range el.Styles {
		st := st
		if styled(st.Prop) {
			continue
		}
		mask, always := maskOf(st.Expr)
		rt.Style(s, n, st.Prop, mask, always, func() string { return e.str(st.Expr) })
	}
	for _, l := range el.Listen {
		in.listener(l, n, s, e)
	}
	for _, b := range el.Binds {
		in.twoWay(b, n, s, e, owned(b.Prop))
	}
}

func (in *instance) listener(l *compiler.Listener, n oneui.NodeID, s *rt.Scope, e *env) {
	rt.Listen(s, n, l.Event, func(ev *oneui.Event) {
		in.guard(func() {
			h := *e
			h.ev = ev
			switch {
			case l.Inline != nil:
				h.run(l.Inline)
			default:
				m := methodOf(in.rv, l.Method.Name)
				var args []reflect.Value
				if l.Payload {
					args = append(args, reflect.ValueOf(ev))
				}
				callValue(m, args)
			}
		})
	})
}

func (in *instance) twoWay(b *compiler.TwoWay, n oneui.NodeID, s *rt.Scope, e *env, yield bool) {
	mask, always := maskOf(b.Target)
	store := func(v reflect.Value) {
		in.guard(func() {
			if b.Field != nil {
				e.setState(b.Field.Name, v)
				return
			}
			st := &compiler.Stmts{Uses: b.Target.Uses}
			e.assignPart(st, b.Target.Node, v)
		})
	}
	if b.Prop == "checked" {
		bind := rt.BindChecked
		if yield {
			bind = rt.ListenChecked
		}
		bind(s, n, mask, always, func() bool { return e.boolean(b.Target) }, func(v bool) { store(reflect.ValueOf(v)) })
		return
	}
	get := func() string {
		v := e.expr(b.Target)
		if b.Kind == compiler.KString {
			return format(v)
		}
		return format(v)
	}
	bind := rt.BindValue
	if yield {
		bind = rt.ListenValue
	}
	bind(s, n, "input", mask, always, get, func(text string) {
		in.guard(func() {
			cur := deref(e.expr(b.Target))
			switch {
			case !cur.IsValid() || cur.Kind() == reflect.String:
				store(reflect.ValueOf(text))
			case cur.Kind() >= reflect.Uint && cur.Kind() <= reflect.Uintptr:
				if x, err := strconv.ParseUint(text, 10, cur.Type().Bits()); err == nil {
					store(reflect.ValueOf(x).Convert(cur.Type()))
				}
			case isInt(cur.Kind()):
				if x, err := strconv.ParseInt(text, 10, 64); err == nil {
					store(reflect.ValueOf(x).Convert(cur.Type()))
				}
			case isFloat(cur.Kind()):
				if x, err := strconv.ParseFloat(text, 64); err == nil {
					store(reflect.ValueOf(x).Convert(cur.Type()))
				}
			}
		})
	})
	_ = b.Event
}

func (in *instance) ifBlock(f *compiler.If, s *rt.Scope, e *env, parent, before oneui.NodeID, top bool) {
	var xs []*compiler.Expr
	for _, br := range f.Branches {
		xs = append(xs, br.Cond)
	}
	mask, always := maskOf(xs...)
	pick := func() int {
		for i, br := range f.Branches {
			if e.boolean(br.Cond) {
				return i
			}
		}
		if f.HasElse {
			return len(f.Branches)
		}
		return -1
	}
	var branches []func(*rt.Scope, oneui.NodeID, oneui.NodeID)
	add := func(body compiler.Block) {
		branches = append(branches, func(ss *rt.Scope, p, b oneui.NodeID) { in.block(body, ss, e, p, b, true, nil) })
	}
	for _, br := range f.Branches {
		add(br.Body)
	}
	if f.HasElse {
		add(f.Else)
	}
	rt.If(s, parent, before, top, mask, always, pick, branches...)
}

func (in *instance) eachBlock(f *compiler.Each, s *rt.Scope, e *env, parent, before oneui.NodeID, top bool) {
	mask, always := maskOf(f.List)
	rows := func(item any, idx int) *env {
		cell := item
		return e.with(
			&rowVar{name: f.Item, get: func() reflect.Value { return reflect.ValueOf(cell) }, set: func(v reflect.Value) { cell = v.Interface() }},
			&rowVar{name: f.Index, get: func() reflect.Value { return reflect.ValueOf(idx) }},
		)
	}
	rt.Each[any, any](s, parent, before, top, mask, always,
		func() []any {
			v := deref(e.expr(f.List))
			if !v.IsValid() {
				return nil
			}
			out := make([]any, v.Len())
			for i := range out {
				out[i] = v.Index(i).Interface()
			}
			return out
		},
		func(item any, idx int) any {
			k := rows(item, idx).expr(f.Key)
			if !k.IsValid() {
				return nil
			}
			return k.Interface()
		},
		func(ss *rt.Scope, row *rt.Row[any], p, b oneui.NodeID) {
			re := e.with(
				&rowVar{name: f.Item, get: func() reflect.Value { return reflect.ValueOf(row.Item) },
					set: func(v reflect.Value) { row.Item = v.Interface() }},
				&rowVar{name: f.Index, get: func() reflect.Value { return reflect.ValueOf(row.Index) }},
			)
			in.block(f.Body, ss, re, p, b, true, nil)
		})
}

func (in *instance) child(ch *compiler.Child, s *rt.Scope, e *env, parent, before oneui.NodeID, top bool) {
	mk, err := lookupFactory(ch.Comp.Pkg.ImportPath, ch.Comp.Name)
	if err != nil {
		in.ctx.Report(err)
		return
	}
	child := mk()
	crv := reflect.ValueOf(child)
	set := func(name string, v reflect.Value) {
		in.guard(func() {
			m := crv.MethodByName("Set" + name)
			if !m.IsValid() {
				fail("%s has no parameter %s", ch.Comp.Name, name)
			}
			callValue(m, []reflect.Value{v})
		})
	}
	for _, p := range ch.Params {
		p := p
		name := p.Field.Name
		switch {
		case p.Callback != nil:
			m := crv.MethodByName("Set" + name)
			ft := m.Type().In(0)
			fn := reflect.MakeFunc(ft, func(args []reflect.Value) []reflect.Value {
				ce := e
				if len(p.CallbackArgs) > 0 {
					c := *e
					c.locals = map[string]reflect.Value{}
					for k, v := range e.locals {
						c.locals[k] = v
					}
					for i, nm := range p.CallbackArgs {
						c.locals[nm] = args[i]
					}
					ce = &c
				}
				in.guard(func() { ce.run(p.Callback) })
				return nil
			})
			set(name, fn)
		case p.Expr != nil:
			mask, always := maskOf(p.Expr)
			set(name, e.expr(p.Expr))
			s.Watch(mask, always, func() { set(name, e.expr(p.Expr)) })
		case p.Parts != nil:
			mask, always := partsMask(p.Parts)
			set(name, reflect.ValueOf(e.parts(p.Parts)))
			s.Watch(mask, always, func() { set(name, reflect.ValueOf(e.parts(p.Parts))) })
		default:
			in.guard(func() { set(name, literalValue(p.Literal)) })
		}
	}
	if len(ch.Slots) > 0 || ch.Forward != nil {
		slots := rt.Slots{}
		if ch.Forward != nil {
			in.forward(ch.Forward, s, e, slots)
		}
		for _, sl := range ch.Slots {
			sl := sl
			slots[sl.Name] = func(p, b oneui.NodeID) *rt.Scope {
				ss := s.Sub()
				in.block(sl.Body, ss, e, p, b, true, nil)
				return ss
			}
		}
		if a, ok := child.(interface{ SetRuntime(any) }); ok {
			rt.SetSlots(a, slots)
		}
	}
	s.Mount(parent, child, before, top)
}

// forward is the reload build's counterpart of the generated ForwardSlot entries.
func (in *instance) forward(f *compiler.Elem, s *rt.Scope, e *env, slots rt.Slots) {
	for _, a := range f.Attrs {
		switch a.Name {
		case "class":
		case "style":
			for _, d := range compiler.ParseStaticStyle(a.Static) {
				slots[rt.ForwardStyle(d[0])] = nil
			}
		default:
			slots[rt.ForwardAttr(a.Name)] = nil
		}
	}
	for _, st := range f.Styles {
		slots[rt.ForwardStyle(st.Prop)] = nil
	}
	for _, b := range f.Binds {
		slots[rt.ForwardAttr(b.Prop)] = nil
	}
	slots[rt.ForwardSlot] = func(n, _ oneui.NodeID) *rt.Scope {
		fs := s.Sub()
		rest := *f
		rest.Attrs, rest.Classes, rest.Children, rest.Scoped = nil, nil, nil, false
		var class *compiler.IAttr
		for _, a := range f.Attrs {
			if a.Name == "class" {
				class = a
			} else {
				rest.Attrs = append(rest.Attrs, a)
			}
		}
		if class != nil || len(f.Classes) > 0 {
			fs.OnClasses(func(cls *rt.ClassSet) {
				if class != nil {
					classSource(cls, fs, e, class)
				}
				for _, c := range f.Classes {
					c := c
					mask, always := maskOf(c.Cond)
					cls.Toggle(fs, c.Name, mask, always, func() bool { return e.boolean(c.Cond) })
				}
			})
		}
		in.attributes(&rest, n, fs, e, nil)
		return fs
	}
}

// classSource puts one class attribute into the class set of a forward-attrs element.
func classSource(cls *rt.ClassSet, s *rt.Scope, e *env, a *compiler.IAttr) {
	if a.Parts == nil {
		cls.Static(a.Static)
		return
	}
	mask, always := partsMask(a.Parts)
	cls.Value(s, mask, always, func() string { return e.parts(a.Parts) })
}

package ui

import (
	"math"
	"sort"
)

// transformOf returns the element's own transform in screen coordinates as a
// row-vector affine matrix [m11 m12 m21 m22 m31 m32]: scale and rotate about
// the border-box centre, then translate.
func (t *Tree) transformOf(e *Element) ([6]float64, bool) {
	c := e.computed
	tx, _ := t.resolve(c.length(pTranslateX), e.abs.W)
	ty, _ := t.resolve(c.length(pTranslateY), e.abs.H)
	rot, sc := c.float(pRotate), c.float(pScale)
	if tx == 0 && ty == 0 && rot == 0 && sc == 1 {
		return [6]float64{1, 0, 0, 1, 0, 0}, true
	}
	r := rot * math.Pi / 180
	cs, sn := math.Cos(r), math.Sin(r)
	m11, m12, m21, m22 := sc*cs, sc*sn, -sc*sn, sc*cs
	cx, cy := e.abs.X+e.abs.W/2, e.abs.Y+e.abs.H/2
	m31 := cx - (cx*m11 + cy*m21) + tx
	m32 := cy - (cx*m12 + cy*m22) + ty
	return [6]float64{m11, m12, m21, m22, m31, m32}, false
}

// HitTest returns the topmost element under the point (screen coordinates),
// honouring paint order and z-index, clipping, transforms, display and
// visibility, and pointer-events. It returns nil outside the viewport.
func (t *Tree) HitTest(x, y float64) *Element {
	t.ensure()
	return t.hit(t.root, x, y)
}

func sortedByZ(kids []*Element) []*Element {
	need := false
	for _, k := range kids {
		if k.computed.float(pZIndex) != 0 {
			need = true
		}
	}
	if !need {
		return kids
	}
	out := append([]*Element(nil), kids...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].computed.float(pZIndex) < out[j].computed.float(pZIndex) })
	return out
}

func (t *Tree) hit(e *Element, x, y float64) *Element {
	if !e.inFlow() {
		return nil
	}
	if m, id := t.transformOf(e); !id {
		det := m[0]*m[3] - m[1]*m[2]
		if det == 0 {
			return nil
		}
		qx, qy := x-m[4], y-m[5]
		x, y = (qx*m[3]-qy*m[2])/det, (qy*m[0]-qx*m[1])/det
	}
	inside := e.abs.Contains(x, y)
	if !inside && (OverflowMode(e.computed.enum(pOverflowX)).clips() || OverflowMode(e.computed.enum(pOverflowY)).clips() || e.parent == nil) {
		return nil
	}
	kids := sortedByZ(e.children)
	for i := len(kids) - 1; i >= 0; i-- {
		if h := t.hit(kids[i], x, y); h != nil {
			return h
		}
	}
	if inside && PointerEvents(e.computed.enum(pPointerEvents)) != PointerNone && VisibilityMode(e.computed.enum(pVisibility)) == VisibilityVisible {
		return e
	}
	return nil
}

// --- focus ---

func (e *Element) canFocus() bool {
	return e.focusable && e.EffectivelyEnabled() && e.EffectivelyVisible() && e.tree != nil && e.computed != nil && DisplayMode(e.computed.enum(pDisplay)) != DisplayNone
}

// Focused returns the element holding keyboard focus, or nil.
func (t *Tree) Focused() *Element { return t.focused }

// Hovered returns the deepest element under the pointer, or nil.
func (t *Tree) Hovered() *Element { return t.hovered }

// PointerCaptor returns the element capturing the pointer, or nil.
func (t *Tree) PointerCaptor() *Element { return t.captor }

// Cursor returns the cursor shape to show over the hovered element, never
// [CursorAuto]: auto resolves to [CursorText] when the element or an ancestor
// takes typed text ([Element.AcceptsText]) and to [CursorDefault] elsewhere.
func (t *Tree) Cursor() CursorShape { return t.cursor }

// Focus gives e keyboard focus, or clears focus for nil. It reports false
// (and leaves focus alone) when e cannot take focus: not focusable,
// disabled, hidden or not in the tree. Blur handlers run before focus handlers.
func (t *Tree) Focus(e *Element) bool {
	t.ensure()
	if e == nil {
		t.setFocus(nil)
		return true
	}
	if e.tree != t || !e.canFocus() {
		return false
	}
	t.setFocus(e)
	return true
}

func (t *Tree) setFocus(e *Element) {
	old := t.focused
	if old == e {
		return
	}
	t.focused = e
	if old != nil {
		old.focused = false
		old.run(old.onBlur)
	}
	if e != nil {
		e.focused = true
		e.run(e.onFocus)
	}
}

// RequestFocus asks for e to take focus at the end of the next Update, once
// the element is laid out and enabled.
func (t *Tree) RequestFocus(e *Element) { t.pendingFocus = e }

func (t *Tree) validateFocus() {
	if f := t.focused; f != nil && (f.tree != t || !f.canFocus()) {
		t.setFocus(nil)
	}
	if h := t.hovered; h != nil && h.tree != t {
		t.setHover(nil)
	}
	if c := t.captor; c != nil && c.tree != t {
		t.captor = nil
	}
}

// TextInputTarget returns the focused element when it accepts text, else nil.
func (t *Tree) TextInputTarget() *Element {
	if f := t.focused; f != nil && f.acceptsTxt {
		return f
	}
	return nil
}

// TextInputArea returns the caret rectangle in screen coordinates of the text input target.
func (t *Tree) TextInputArea() (Rect, bool) {
	if f := t.TextInputTarget(); f != nil && f.caretArea != nil {
		return f.caretArea()
	}
	return Rect{}, false
}

func (t *Tree) focusables(scope *Element) []*Element {
	var out []*Element
	var rec func(e *Element)
	rec = func(e *Element) {
		if !e.inFlow() {
			return // a hidden subtree has no focusable elements; its siblings still do
		}
		if e.canFocus() {
			out = append(out, e)
		}
		for _, c := range e.children {
			rec(c)
		}
	}
	rec(scope)
	return out
}

// MoveFocus moves focus: NavNext and NavPrevious follow the tab order
// (positive tab indices ascending, then zero in document order) and wrap,
// inside the nearest focus-trapping ancestor of the focused element; the
// directions move to the nearest focusable element that way. With nothing
// focused it focuses the first element of the tab order. It reports
// whether focus moved.
func (t *Tree) MoveFocus(dir NavDirection) bool {
	t.ensure()
	scope := t.root
	if f := t.focused; f != nil {
		for a := f; a != nil; a = a.parent {
			if a.trapsFocus {
				scope = a
				break
			}
		}
	}
	list := t.focusables(scope)
	if len(list) == 0 {
		return false
	}
	cur := t.focused
	if dir == NavNext || dir == NavPrevious {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i].tabIndex, list[j].tabIndex
			if (a > 0) != (b > 0) {
				return a > 0
			}
			return a > 0 && a < b
		})
		idx := -1
		for i, e := range list {
			if e == cur {
				idx = i
			}
		}
		switch {
		case idx < 0:
			idx = 0
		case dir == NavNext:
			idx = (idx + 1) % len(list)
		default:
			idx = (idx + len(list) - 1) % len(list)
		}
		return t.Focus(list[idx])
	}
	if cur == nil {
		return t.Focus(list[0])
	}
	cx, cy := cur.abs.X+cur.abs.W/2, cur.abs.Y+cur.abs.H/2
	var best *Element
	bestScore := math.Inf(1)
	for _, e := range list {
		if e == cur {
			continue
		}
		ex, ey := e.abs.X+e.abs.W/2, e.abs.Y+e.abs.H/2
		dx, dy := ex-cx, ey-cy
		var primary, cross float64
		switch dir {
		case NavRight:
			primary, cross = dx, math.Abs(dy)
		case NavLeft:
			primary, cross = -dx, math.Abs(dy)
		case NavDown:
			primary, cross = dy, math.Abs(dx)
		case NavUp:
			primary, cross = -dy, math.Abs(dx)
		}
		if primary <= 0 {
			continue
		}
		if s := primary + 2*cross; s < bestScore {
			best, bestScore = e, s
		}
	}
	return best != nil && t.Focus(best)
}

// --- pointer and input ---

func (t *Tree) setHover(h *Element) {
	old := t.hovered
	if old == h {
		return
	}
	chain := func(e *Element) map[*Element]bool {
		m := map[*Element]bool{}
		for ; e != nil; e = e.parent {
			m[e] = true
		}
		return m
	}
	oc, nc := chain(old), chain(h)
	for e := old; e != nil; e = e.parent {
		if !nc[e] {
			e.hovered = false
			e.run(e.onLeave)
		}
	}
	var enter []*Element
	for e := h; e != nil; e = e.parent {
		if !oc[e] {
			enter = append(enter, e)
		}
	}
	for i := len(enter) - 1; i >= 0; i-- {
		enter[i].hovered = true
		enter[i].run(enter[i].onEnter)
	}
	t.hovered = h
}

func (t *Tree) bubble(target *Element, ev *Event) bool {
	for e := target; e != nil; e = e.parent {
		if ev.Kind == Cancel {
			e.run(e.onCancel)
		}
		for _, h := range e.handlers {
			if h.kind == ev.Kind && h.fn(target, ev) {
				return true
			}
		}
	}
	return false
}

// click runs the click handlers of the nearest enabled ancestor-or-self of e that has any.
func (t *Tree) click(e *Element) bool {
	for a := e; a != nil; a = a.parent {
		if len(a.onClick) > 0 && a.EffectivelyEnabled() {
			for _, f := range a.onClick {
				f()
			}
			return true
		}
	}
	return false
}

// Invoke clicks e as if activated from the keyboard. It reports whether a
// click handler ran; a disabled element does nothing.
func (t *Tree) Invoke(e *Element) bool {
	if e == nil || e.tree != t || !e.EffectivelyEnabled() {
		return false
	}
	return t.click(e)
}

// CapturePointer routes pointer events to e until [Tree.ReleasePointer].
func (t *Tree) CapturePointer(e *Element) { t.captor = e }

// ReleasePointer ends pointer capture.
func (t *Tree) ReleasePointer() { t.captor = nil }

func (t *Tree) scroller(from *Element, dx, dy float64) *Element {
	for e := from; e != nil; e = e.parent {
		ox, oy := OverflowMode(e.computed.enum(pOverflowX)), OverflowMode(e.computed.enum(pOverflowY))
		canY := (oy == OverflowScroll || oy == OverflowAuto) && e.maxScroll.Y > 0 && dy != 0
		canX := (ox == OverflowScroll || ox == OverflowAuto) && e.maxScroll.X > 0 && dx != 0
		if canX || canY {
			return e
		}
	}
	return nil
}

// Dispatch routes one input event and reports whether something handled
// it. Pointer events go to the element under the pointer (or the capturing
// element), keyboard and text events to the focused element, bubbling to
// ancestors. Unconsumed keys do the standard things: Tab moves focus,
// Enter and Space click the focused element, Escape cancels and the arrow
// keys move focus when [Tree.ArrowKeysNavigate] is on.
func (t *Tree) Dispatch(ev *Event) bool {
	t.ensure()
	if t.InputObserver != nil {
		t.InputObserver(ev)
	}
	switch ev.Kind {
	case PointerMove:
		h := t.HitTest(ev.X, ev.Y)
		t.setHover(h)
		if h != nil {
			t.cursor = resolveCursor(h)
		} else {
			t.cursor = CursorDefault
		}
		if tgt := t.pointerTarget(h); tgt != nil {
			t.bubble(tgt, ev)
		}
		return true
	case PointerLeave:
		t.setHover(nil)
		t.cursor = CursorDefault
		return true
	case PointerDown:
		h := t.HitTest(ev.X, ev.Y)
		t.setHover(h)
		tgt := t.pointerTarget(h)
		if tgt == nil || !tgt.EffectivelyEnabled() {
			return true
		}
		if ev.Button == 0 {
			for a := tgt; a != nil; a = a.parent {
				a.pressed = true
			}
			t.pressedOn = tgt
			for a := tgt; a != nil; a = a.parent {
				if a.canFocus() {
					t.Focus(a)
					break
				}
			}
		}
		t.bubble(tgt, ev)
		return true
	case PointerUp:
		h := t.HitTest(ev.X, ev.Y)
		tgt := t.pointerTarget(h)
		if tgt != nil && tgt.EffectivelyEnabled() {
			t.bubble(tgt, ev)
		}
		down := t.pressedOn
		if ev.Button == 0 {
			for a := down; a != nil; a = a.parent {
				a.pressed = false
			}
			t.pressedOn = nil
		}
		if down != nil && tgt == down && ev.Button == 0 && down.EffectivelyEnabled() {
			t.click(down)
		}
		return true
	case Wheel:
		h := t.HitTest(ev.X, ev.Y)
		tgt := t.pointerTarget(h)
		if tgt == nil {
			return false
		}
		if t.bubble(tgt, ev) {
			return true
		}
		if s := t.scroller(tgt, ev.DeltaX, ev.DeltaY); s != nil {
			s.ScrollTo(s.scrollX+ev.DeltaX, s.scrollY+ev.DeltaY)
			return true
		}
		return false
	case Navigate:
		return t.MoveFocus(ev.Direction)
	case Activate:
		return t.focused != nil && t.Invoke(t.focused)
	case Cancel:
		if t.focused == nil {
			return false
		}
		return t.bubble(t.focused, ev)
	case KeyDown, KeyUp, TextInput, Composition:
		if f := t.focused; f != nil && t.bubble(f, ev) {
			return true
		}
		if ev.Kind == KeyDown {
			return t.defaultKey(ev)
		}
		return t.focused != nil
	}
	return false
}

func (t *Tree) pointerTarget(h *Element) *Element {
	if t.captor != nil {
		return t.captor
	}
	return h
}

func (t *Tree) defaultKey(ev *Event) bool {
	switch ev.Key {
	case "Tab":
		if ev.Mods&ModShift != 0 {
			return t.MoveFocus(NavPrevious)
		}
		return t.MoveFocus(NavNext)
	case "Enter", " ":
		return t.focused != nil && t.Invoke(t.focused)
	case "Escape":
		return t.Dispatch(&Event{Kind: Cancel})
	}
	if t.ArrowKeysNavigate {
		switch ev.Key {
		case "ArrowUp":
			return t.MoveFocus(NavUp)
		case "ArrowDown":
			return t.MoveFocus(NavDown)
		case "ArrowLeft":
			return t.MoveFocus(NavLeft)
		case "ArrowRight":
			return t.MoveFocus(NavRight)
		}
	}
	return false
}

// resolveCursor applies the auto keyword of CSS UI 4 section 5.1.
func resolveCursor(e *Element) CursorShape {
	if c := CursorShape(e.computed.enum(pCursor)); c != CursorAuto {
		return c
	}
	for ; e != nil; e = e.parent {
		if e.acceptsTxt {
			return CursorText
		}
	}
	return CursorDefault
}

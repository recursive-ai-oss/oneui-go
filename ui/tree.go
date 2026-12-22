package ui

import (
	"maps"
	"math"
	"slices"
	"strings"
)

type sheetRule struct {
	sel   complexSel
	spec  int
	style Style
}

// StyleSheet is an ordered list of rules, each a selector (or a
// comma-separated list) and a block of declarations. Rules apply by
// specificity, then by position: later sheets and later rules win ties.
// Build one, add it to a tree with [Tree.AddStyleSheet] and keep the
// pointer to remove or replace it later.
type StyleSheet struct{ rules []sheetRule }

// NewStyleSheet returns an empty sheet.
func NewStyleSheet() *StyleSheet { return &StyleSheet{} }

// Rule appends a rule: build fills the declarations. It returns
// [ErrSelector] for a selector that does not parse and [ErrStyle] when a
// name-based declaration in the block is invalid; in both cases no rule is added.
func (s *StyleSheet) Rule(selector string, build func(*Style)) error {
	list, err := parseSelector(selector)
	if err != nil {
		return err
	}
	var st Style
	build(&st)
	if st.err != nil {
		return st.err
	}
	for _, c := range list {
		s.rules = append(s.rules, sheetRule{sel: c, spec: c.specificity(), style: st})
	}
	return nil
}

// Include appends a copy of the other sheet's rules at this point.
func (s *StyleSheet) Include(other *StyleSheet) {
	if other != nil {
		s.rules = append(s.rules, other.rules...)
	}
}

type rule struct {
	spec, order int
	style       *Style
}

// Tree is a retained element tree with a viewport, style sheets, layout,
// focus and pointer state, and tweens. Create one with [NewTree]; it is
// not safe for concurrent use.
type Tree struct {
	root     *Element
	measurer TextMeasurer
	width    float64
	height   float64
	scale    float64
	sheets   []*StyleSheet
	pass     uint64
	dirty    bool

	focused, hovered, captor, pressedOn *Element
	pendingFocus                        *Element
	cursor                              CursorShape
	values                              map[any]any

	// Scratch kept between updates so that a frame allocates little: the style being measured,
	// the cascade's matches and one flex layout buffer per level of nesting in use.
	measuring TextStyle
	matched   []matchedRule
	applied   []*Style
	flexFree  []*flexScratch
	// Sizes of the last frame, to size the next one's lists.
	commands, textRuns, textLines int

	// Tweens drives animations tied to this tree; [Tree.Advance] steps it.
	Tweens *TweenSet
	// InputObserver, when set, sees every event before it is routed.
	InputObserver func(*Event)
	// ArrowKeysNavigate makes unconsumed arrow keys move focus to the
	// nearest focusable element in that direction (default true).
	ArrowKeysNavigate bool
}

// NewTree returns a tree sized 1280 by 720 at scale 1 whose root is a
// column that stretches its children. A nil measurer means
// [MonospaceMeasurer].
func NewTree(m TextMeasurer) *Tree {
	if m == nil {
		m = MonospaceMeasurer{}
	}
	t := &Tree{measurer: m, width: 1280, height: 720, scale: 1, dirty: true, ArrowKeysNavigate: true, Tweens: &TweenSet{}}
	t.root = NewElement("Box")
	t.root.Style(func(s *Style) { s.Direction(DirectionColumn).AlignItems(AlignStretch) })
	t.root.tree = t
	return t
}

// SetValue stores a value in the tree under key, for layers built on the tree
// (the widget kit keeps its clipboards here). Like context.WithValue, use an
// unexported key type of your own so keys cannot collide. A nil v removes the
// key.
func (t *Tree) SetValue(key, v any) {
	if v == nil {
		delete(t.values, key)
		return
	}
	if t.values == nil {
		t.values = map[any]any{}
	}
	t.values[key] = v
}

// Value returns the value stored with [Tree.SetValue], or nil.
func (t *Tree) Value(key any) any { return t.values[key] }

// Root returns the root element, always sized to the viewport.
func (t *Tree) Root() *Element { return t.root }

// Width returns the viewport width in pixels.
func (t *Tree) Width() float64 { return t.width }

// Height returns the viewport height in pixels.
func (t *Tree) Height() float64 { return t.height }

// Scale returns the device scale; "ui" lengths multiply by it.
func (t *Tree) Scale() float64 { return t.scale }

// SetViewport sets the size in pixels and the scale. Every value must be
// positive: otherwise it returns [ErrInvalidArgument] and changes nothing.
func (t *Tree) SetViewport(w, h, scale float64) error {
	if !(w > 0) || !(h > 0) || !(scale > 0) || math.IsInf(w+h+scale, 0) {
		return argErr("viewport %gx%g at scale %g must be positive and finite", w, h, scale)
	}
	t.width, t.height, t.scale = w, h, scale
	t.dirty = true
	return nil
}

// Measurer returns the text measurer.
func (t *Tree) Measurer() TextMeasurer { return t.measurer }

// AddStyleSheet appends a sheet; it wins ties against sheets added before.
func (t *Tree) AddStyleSheet(s *StyleSheet) { t.sheets = append(t.sheets, s); t.dirty = true }

// RemoveStyleSheet removes the sheet, reporting whether it was present.
func (t *Tree) RemoveStyleSheet(s *StyleSheet) bool {
	for i, x := range t.sheets {
		if x == s {
			t.sheets = append(t.sheets[:i:i], t.sheets[i+1:]...)
			t.dirty = true
			return true
		}
	}
	return false
}

// ReplaceStyleSheet puts replacement where existing was in the cascade,
// reporting whether existing was present.
func (t *Tree) ReplaceStyleSheet(existing, replacement *StyleSheet) bool {
	for i, x := range t.sheets {
		if x == existing {
			t.sheets[i] = replacement
			t.dirty = true
			return true
		}
	}
	return false
}

func (t *Tree) forget(e *Element) { t.dirty = true }

// Find returns the first element in document order with the id, nil when none.
func (t *Tree) Find(id string) *Element {
	var found *Element
	t.walk(t.root, func(e *Element) bool {
		if e.id == id {
			found = e
			return false
		}
		return true
	})
	return found
}

func (t *Tree) walk(e *Element, f func(*Element) bool) bool {
	if !f(e) {
		return false
	}
	for _, c := range e.children {
		if !t.walk(c, f) {
			return false
		}
	}
	return true
}

// Query returns the elements matching the selector in document order. A
// selector that does not parse returns [ErrSelector].
func (t *Tree) Query(selector string) ([]*Element, error) {
	list, err := parseSelector(selector)
	if err != nil {
		return nil, err
	}
	var out []*Element
	t.walk(t.root, func(e *Element) bool {
		if list.matches(e) {
			out = append(out, e)
		}
		return true
	})
	return out, nil
}

// Update refreshes everything derived from state: bindings and keyed
// children, the cascade, layout, scroll positions, focus validity and a
// pending [Tree.RequestFocus]. Call it once per frame.
func (t *Tree) Update() {
	t.pass++
	t.dirty = false
	t.walk(t.root, func(e *Element) bool {
		e.syncBindings()
		return true
	})
	t.cascadeAll()
	t.root.bounds = Rect{0, 0, t.width, t.height}
	t.root.lx0 = boxInsets{}
	t.root.layoutContent(t)
	t.updateAbs(t.root, 0, 0)
	t.validateFocus()
	if p := t.pendingFocus; p != nil {
		t.pendingFocus = nil
		t.Focus(p)
	}
}

func (t *Tree) ensure() {
	if t.dirty {
		t.Update()
	}
}

func (e *Element) syncBindings() {
	if e.bindText != nil {
		e.text = e.bindText()
	}
	for _, b := range e.bindClass {
		e.SetClass(b.name, b.on())
	}
	if e.bindEnabled != nil {
		e.disabled = !e.bindEnabled()
	}
	if e.bindVisible != nil {
		e.hidden = !e.bindVisible()
	}
	if e.sync != nil {
		e.sync()
	}
	for _, f := range e.onUpdate {
		f(e)
	}
}

func (t *Tree) cascadeAll() {
	t.cascade(t.root, nil, nil)
}

type matchedRule struct {
	spec int
	st   *Style
}

func (t *Tree) cascade(e *Element, parent *ComputedStyle, tokens map[string]StyleValue) {
	ms := t.matched[:0]
	for _, sh := range t.sheets {
		for i := range sh.rules {
			r := &sh.rules[i]
			if r.sel.matches(e) {
				ms = append(ms, matchedRule{r.spec, &r.style})
			}
		}
	}
	// Matches are in sheet order, which a stable sort by specificity keeps among equals.
	slices.SortStableFunc(ms, func(a, b matchedRule) int { return a.spec - b.spec })
	styles := t.applied[:0]
	for _, m := range ms {
		styles = append(styles, m.st)
	}
	styles = append(styles, &e.inline)
	for _, f := range e.bound {
		b := &Style{}
		f(b)
		styles = append(styles, b)
	}
	t.matched, t.applied = ms, styles // done with both before the children reuse them
	var c ComputedStyle
	for i := range props {
		c.v[i] = props[i].init
	}
	if parent != nil {
		for i := range props {
			if props[i].inherited {
				c.v[i] = parent.v[i]
			}
		}
	}
	c.tokens = tokens
	owned := false
	for _, st := range styles {
		for _, d := range st.decls {
			switch d.kind {
			case declToken, declTokenFrom:
				v := d.val
				if d.kind == declTokenFrom {
					var ok bool
					if v, ok = c.tokens[d.other]; !ok {
						v = d.fallback
						if !v.IsSet() {
							continue
						}
					}
				}
				if !owned {
					n := make(map[string]StyleValue, len(c.tokens)+1)
					for k, x := range c.tokens {
						n[k] = x
					}
					c.tokens, owned = n, true
				}
				c.tokens[d.name] = v
			}
		}
	}
	for _, st := range styles {
		for _, d := range st.decls {
			switch d.kind {
			case declValue:
				c.v[d.prop] = d.val
			case declVar:
				v, ok := c.tokens[d.name]
				if ok {
					if cv, err := props[d.prop].coerce(v); err == nil {
						c.v[d.prop] = cv
						continue
					}
				}
				if d.fallback.IsSet() {
					if cv, err := props[d.prop].coerce(d.fallback); err == nil {
						c.v[d.prop] = cv
					}
				}
			}
		}
	}
	// An element whose style did not change keeps its ComputedStyle, so an update of a still tree
	// allocates none.
	if old := e.computed; old == nil || old.v != c.v || !maps.Equal(old.tokens, c.tokens) {
		n := c
		e.computed = &n
	}
	for _, ch := range e.children {
		t.cascade(ch, e.computed, e.computed.tokens)
	}
}

// TryColorToken returns the colour token visible at the root, such as
// "--accent" defined by a ":root" rule. It reports false for an undefined
// token or one that is not a colour.
func (t *Tree) TryColorToken(name string) (Color, bool) {
	if t.root.computed == nil {
		t.ensure()
	}
	v, ok := t.root.computed.tokens[name]
	if !ok {
		return Color{}, false
	}
	return v.Color()
}

func (t *Tree) textStyle(e *Element) TextStyle {
	c := e.computed
	fs, _ := t.resolve(c.length(pFontSize), 0)
	lh, _ := t.resolve(c.length(pLineHeight), fs)
	ls, _ := t.resolve(c.length(pLetterSpacing), 0)
	return TextStyle{
		Family: c.v[pFontFamily].txt, Size: fs, Weight: int(c.float(pFontWeight)),
		Italic: FontStyle(c.enum(pFontStyle)) == FontItalic, LineHeight: lh, LetterSpacing: ls,
		WhiteSpace: WhiteSpace(c.enum(pWhiteSpace)),
	}
}

// TextStyleOf returns the resolved text style of the element as of the last Update.
func (t *Tree) TextStyleOf(e *Element) TextStyle {
	t.ensure()
	return t.textStyle(e)
}

// Advance steps the tree's tweens by seconds and updates the tree.
func (t *Tree) Advance(seconds float64) {
	_ = t.Tweens.Advance(seconds)
	t.Update()
}

// --- element geometry accessors ---

// Bounds returns the border box relative to the parent's border-box origin as of the last Update.
func (e *Element) Bounds() Rect { return e.bounds }

// AbsoluteBounds returns the border box in screen coordinates, scroll offsets applied.
func (e *Element) AbsoluteBounds() Rect { return e.abs }

// IntrinsicSize returns the natural size of the element's own content (text or image), zero for containers.
func (e *Element) IntrinsicSize() Point { return Point{e.intrinsicW, e.intrinsicH} }

// ScrollSize returns the extent of the content, at least the client size.
func (e *Element) ScrollSize() Point { return Point{e.scrollW, e.scrollH} }

// MaxScroll returns how far the content can scroll on each axis.
func (e *Element) MaxScroll() Point { return e.maxScroll }

// Scroll returns the current scroll offset.
func (e *Element) Scroll() Point { return Point{e.scrollX, e.scrollY} }

// ScrollTo sets the scroll offset, clamped to [0, MaxScroll]. An element
// whose overflow is visible does not scroll and ignores the call.
func (e *Element) ScrollTo(x, y float64) {
	if e.tree != nil {
		e.tree.ensure()
	}
	if e.computed == nil || (OverflowMode(e.computed.enum(pOverflowX)) == OverflowVisible && OverflowMode(e.computed.enum(pOverflowY)) == OverflowVisible) {
		return
	}
	if OverflowMode(e.computed.enum(pOverflowX)).clips() {
		e.scrollX = clamp(x, 0, e.maxScroll.X)
	}
	if OverflowMode(e.computed.enum(pOverflowY)).clips() {
		e.scrollY = clamp(y, 0, e.maxScroll.Y)
	}
	if e.tree != nil {
		e.tree.updateAbs(e.tree.root, 0, 0)
	}
}

// ScrollIntoView scrolls the scroll containers above e just far enough to show it.
func (t *Tree) ScrollIntoView(e *Element) {
	t.ensure()
	for p := e.parent; p != nil; p = p.parent {
		if p.computed == nil || !OverflowMode(p.computed.enum(pOverflowY)).clips() && !OverflowMode(p.computed.enum(pOverflowX)).clips() {
			continue
		}
		in := p.lx0
		view := Rect{p.abs.X + in.b[3], p.abs.Y + in.b[0], p.abs.W - in.b[1] - in.b[3], p.abs.H - in.b[0] - in.b[2]}
		dx, dy := 0.0, 0.0
		if e.abs.X < view.X {
			dx = e.abs.X - view.X
		} else if e.abs.Right() > view.Right() {
			dx = math.Min(e.abs.Right()-view.Right(), e.abs.X-view.X)
		}
		if e.abs.Y < view.Y {
			dy = e.abs.Y - view.Y
		} else if e.abs.Bottom() > view.Bottom() {
			dy = math.Min(e.abs.Bottom()-view.Bottom(), e.abs.Y-view.Y)
		}
		if dx != 0 || dy != 0 {
			p.ScrollTo(p.scrollX+dx, p.scrollY+dy)
		}
	}
}

// TextContent returns the text of the element and its descendants joined by
// spaces. [Element.Text] is the element's own text alone.
func (e *Element) TextContent() string {
	var parts []string
	var rec func(*Element)
	rec = func(x *Element) {
		if x.text != "" {
			parts = append(parts, x.text)
		}
		for _, c := range x.children {
			rec(c)
		}
	}
	rec(e)
	return strings.Join(parts, " ")
}

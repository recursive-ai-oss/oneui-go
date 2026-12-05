package ui

import "strings"

// EventKind identifies an input event delivered through [Tree.Dispatch].
type EventKind uint8

// Event kinds.
const (
	PointerMove EventKind = iota
	PointerDown
	PointerUp
	// PointerLeave is the pointer leaving the window.
	PointerLeave
	PointerEnter
	Wheel
	KeyDown
	KeyUp
	TextInput
	Composition
	Navigate
	Activate
	Cancel
	Click
	Focus
	Blur
)

var eventKindNames = []string{"PointerMove", "PointerDown", "PointerUp", "PointerLeave", "PointerEnter", "Wheel", "KeyDown", "KeyUp", "TextInput", "Composition", "Navigate", "Activate", "Cancel", "Click", "Focus", "Blur"}

// String returns the kind's name, such as "PointerDown".
func (k EventKind) String() string { return enumString(eventKindNames, int(k), "EventKind") }

// ParseEventKind parses a kind name, ignoring case.
func ParseEventKind(s string) (EventKind, error) {
	return parseEnum[EventKind]("EventKind", eventKindNames, s)
}

// Event is one input event. Which fields matter depends on Kind: X and Y
// for pointer and wheel events (in screen coordinates), Button (0 is the
// primary button), DeltaX and DeltaY for the wheel, Key (a DOM
// KeyboardEvent.key value such as "Enter" or " "), Mods and Repeat for keys,
// Text for text input and composition (with Start and End for the
// selection inside the preedit), and Direction for navigation.
type Event struct {
	Kind             EventKind
	X, Y             float64
	Button           int
	DeltaX, DeltaY   float64
	Key              string
	Mods             KeyModifiers
	Repeat           bool
	Text             string
	Start, End       int
	Direction        NavDirection
	consumed, hasKey bool
}

// Handler receives an event that bubbles from its target. target is the
// element the event was aimed at, which may be a descendant of the element
// the handler is attached to. Returning true consumes the event.
type Handler func(target *Element, e *Event) bool

type handlerEntry struct {
	kind EventKind
	fn   Handler
}

type classBinding struct {
	name string
	on   func() bool
}

// Element is a node of the retained tree. It has a kind (a type name that
// selectors match, such as "Box" or "Label"), an optional id, text, classes,
// children, inline and bound styles, event handlers and the flags focus and
// input use. An Element belongs to at most one parent and one [Tree].
//
// Setters that can fail return the element so calls chain; the first error
// is kept for [Element.Err]. Structural methods return errors directly.
// Elements are not safe for concurrent use; build and update them from one
// goroutine.
type Element struct {
	kind, id, text, value, role string
	classes                     []string
	parent                      *Element
	children                    []*Element
	tree                        *Tree
	err                         error

	inline Style
	bound  []func(*Style)

	disabled   bool // own enabled flag, inverted so the zero value is enabled
	hidden     bool
	focusable  bool
	tabIndex   int
	trapsFocus bool
	acceptsTxt bool
	toggled    *bool
	hovered    bool
	pressed    bool
	focused    bool

	handlers []handlerEntry
	onFocus  []func()
	onBlur   []func()
	onEnter  []func()
	onLeave  []func()
	onCancel []func()
	onClick  []func()
	onUpdate []func(*Element)

	bindText    func() string
	bindClass   []classBinding
	bindEnabled func() bool
	bindVisible func() bool
	sync        func() // keyed child synchronisation, see BindChildren

	// image content
	asset       string
	imgW, imgH  float64
	pixelated   bool
	caretArea   func() (Rect, bool)
	textTarget  bool
	tag         any
	computed    *ComputedStyle
	matched     []rule
	bounds, abs Rect
	scrollX     float64
	scrollY     float64
	scrollW     float64
	scrollH     float64
	intrinsicW  float64
	intrinsicH  float64
	textLines   []TextLine
	lx          layoutCache
	maxScroll   Point
	lx0         boxInsets
	fixedAt     *Point
}

// NewElement returns a detached element of the given kind ("Box", "Label",
// or any name your selectors use).
func NewElement(kind string) *Element { return &Element{kind: kind} }

// Kind returns the element's type name.
func (e *Element) Kind() string { return e.kind }

// ID returns the id set by [Element.Named], or "".
func (e *Element) ID() string { return e.id }

// Text returns the element's text content ("" when none).
func (e *Element) Text() string { return e.text }

// SetText sets the text a Label draws and accessibility reads.
func (e *Element) SetText(s string) *Element { e.text = s; return e }

// Value returns the element's value string (what a control currently holds).
func (e *Element) Value() string { return e.value }

// SetValue sets the value string.
func (e *Element) SetValue(s string) *Element { e.value = s; return e }

// Role returns the accessibility role, or "".
func (e *Element) Role() string { return e.role }

// SetRole sets the accessibility role.
func (e *Element) SetRole(s string) *Element { e.role = s; return e }

// Parent returns the parent, nil for a root or a detached element.
func (e *Element) Parent() *Element { return e.parent }

// Children returns the children in order. The slice is the element's own:
// do not modify it.
func (e *Element) Children() []*Element { return e.children }

// ChildAt returns the child at index, nil when out of range.
func (e *Element) ChildAt(i int) *Element {
	if i < 0 || i >= len(e.children) {
		return nil
	}
	return e.children[i]
}

// Tree returns the tree the element belongs to, nil while it is detached.
func (e *Element) Tree() *Tree { return e.tree }

// Err returns the first error recorded by a chaining setter.
func (e *Element) Err() error { return e.err }

func (e *Element) index() int {
	if e.parent != nil {
		for i, c := range e.parent.children {
			if c == e {
				return i
			}
		}
	}
	return -1
}

// Named sets the element's id and returns it.
func (e *Element) Named(id string) *Element { e.id = id; return e }

// Class adds the space-separated class names.
func (e *Element) Class(names string) *Element {
	for _, n := range strings.Fields(names) {
		e.SetClass(n, true)
	}
	return e
}

// Classes returns the class names in the order they were added.
func (e *Element) Classes() []string { return e.classes }

// HasClass reports whether the class is set.
func (e *Element) HasClass(name string) bool {
	for _, c := range e.classes {
		if c == name {
			return true
		}
	}
	return false
}

// SetClass adds or removes a class; setting a class twice keeps one copy.
func (e *Element) SetClass(name string, on bool) *Element {
	for i, c := range e.classes {
		if c == name {
			if !on {
				e.classes = append(e.classes[:i:i], e.classes[i+1:]...)
			}
			return e
		}
	}
	if on {
		e.classes = append(e.classes, name)
	}
	return e
}

// --- tree structure ---

func (e *Element) setTree(t *Tree) {
	e.tree = t
	for _, c := range e.children {
		c.setTree(t)
	}
}

// Contains reports whether other is e or one of its descendants.
func (e *Element) Contains(other *Element) bool {
	for ; other != nil; other = other.parent {
		if other == e {
			return true
		}
	}
	return false
}

func (e *Element) checkAdopt(c *Element) error {
	switch {
	case c == nil:
		return treeErr("nil child")
	case c.parent != nil:
		return treeErr("element %s already has a parent", c.describe())
	case c.Contains(e):
		return treeErr("element %s cannot contain itself or its ancestor", c.describe())
	}
	return nil
}

func (e *Element) describe() string {
	if e.id != "" {
		return e.id
	}
	return "#" + e.kind
}

// Add appends children. It returns [ErrTree] for a child that already has a
// parent or that is e or an ancestor of e; children before the bad one are
// added.
func (e *Element) Add(children ...*Element) error {
	for _, c := range children {
		if err := e.Insert(len(e.children), c); err != nil {
			return err
		}
	}
	return nil
}

// Insert adds a child at index (clamped to the child count). Errors as for
// [Element.Add].
func (e *Element) Insert(index int, c *Element) error {
	if err := e.checkAdopt(c); err != nil {
		return err
	}
	if index < 0 {
		index = 0
	}
	if index > len(e.children) {
		index = len(e.children)
	}
	e.children = append(e.children, nil)
	copy(e.children[index+1:], e.children[index:])
	e.children[index] = c
	c.parent = e
	c.setTree(e.tree)
	return nil
}

// Remove detaches a child, reporting whether it was one.
func (e *Element) Remove(c *Element) bool {
	for i, x := range e.children {
		if x == c {
			e.children = append(e.children[:i:i], e.children[i+1:]...)
			c.parent = nil
			c.detached()
			return true
		}
	}
	return false
}

func (e *Element) detached() {
	if t := e.tree; t != nil {
		t.forget(e)
	}
	e.setTree(nil)
}

// RemoveFromParent detaches the element from its parent, if any.
func (e *Element) RemoveFromParent() {
	if e.parent != nil {
		e.parent.Remove(e)
	}
}

// Clear detaches every child.
func (e *Element) Clear() {
	for _, c := range e.children {
		c.parent = nil
		c.detached()
	}
	e.children = nil
}

// SetChildren makes list the children, in that order: elements already
// children are kept (and so keep their state), others are adopted and the
// rest detached. It returns [ErrTree] and changes nothing if an element of
// list belongs to another parent or is e or an ancestor.
func (e *Element) SetChildren(list []*Element) error {
	have := make(map[*Element]bool, len(e.children))
	for _, c := range e.children {
		have[c] = true
	}
	seen := make(map[*Element]bool, len(list))
	for _, c := range list {
		if c == nil || seen[c] {
			return treeErr("duplicate or nil child")
		}
		seen[c] = true
		if !have[c] {
			if err := e.checkAdopt(c); err != nil {
				return err
			}
		}
	}
	for _, c := range e.children {
		if !seen[c] {
			c.parent = nil
			c.detached()
		}
	}
	e.children = append(e.children[:0:0], list...)
	for _, c := range list {
		if !have[c] {
			c.parent = e
			c.setTree(e.tree)
		}
	}
	return nil
}

// --- flags ---

// Enabled sets the element's own enabled flag (default true).
func (e *Element) Enabled(on bool) *Element { e.disabled = !on; return e }

// IsEnabled returns the element's own enabled flag.
func (e *Element) IsEnabled() bool { return !e.disabled }

// EffectivelyEnabled reports whether the element and all its ancestors are enabled.
func (e *Element) EffectivelyEnabled() bool {
	for a := e; a != nil; a = a.parent {
		if a.disabled {
			return false
		}
	}
	return true
}

// SetVisible sets the element's own visible flag (default true). A hidden
// element and its subtree take no space and draw nothing.
func (e *Element) SetVisible(on bool) *Element { e.hidden = !on; return e }

// IsVisible returns the element's own visible flag.
func (e *Element) IsVisible() bool { return !e.hidden }

// EffectivelyVisible reports whether the element and all its ancestors are visible.
func (e *Element) EffectivelyVisible() bool {
	for a := e; a != nil; a = a.parent {
		if a.hidden {
			return false
		}
	}
	return true
}

// Focusable sets whether the element can take keyboard focus.
func (e *Element) Focusable(on bool) *Element { e.focusable = on; return e }

// IsFocusable returns the focusable flag.
func (e *Element) IsFocusable() bool { return e.focusable }

// Tab sets the tab index: positive values come first in ascending order,
// then zero in document order.
func (e *Element) Tab(i int) *Element { e.tabIndex = i; return e }

// TabIndex returns the tab index.
func (e *Element) TabIndex() int { return e.tabIndex }

// TrapFocus makes Tab and Shift+Tab wrap inside this element's subtree
// while focus is within it.
func (e *Element) TrapFocus(on bool) *Element { e.trapsFocus = on; return e }

// TrapsFocus reports whether the element traps focus.
func (e *Element) TrapsFocus() bool { return e.trapsFocus }

// AcceptsText marks the element as a text field: while it has focus the
// tree reports it as the text input target.
func (e *Element) AcceptsText(on bool) *Element { e.acceptsTxt = on; return e }

// IsAcceptsText returns the text-field flag.
func (e *Element) IsAcceptsText() bool { return e.acceptsTxt }

// SetCaretArea supplies the caret rectangle in screen coordinates for the
// input method while this element is the text target.
func (e *Element) SetCaretArea(f func() (Rect, bool)) *Element { e.caretArea = f; return e }

// Toggled returns the pressed/checked state of a toggle, nil for elements that are not toggles.
func (e *Element) Toggled() *bool { return e.toggled }

// SetToggled sets the toggle state; nil clears it.
func (e *Element) SetToggled(b *bool) *Element { e.toggled = b; return e }

// IsHovered reports whether the pointer is over the element (or a descendant).
func (e *Element) IsHovered() bool { return e.hovered }

// IsPressed reports whether the primary pointer button is down on the element.
func (e *Element) IsPressed() bool { return e.pressed }

// IsFocused reports whether the element has keyboard focus.
func (e *Element) IsFocused() bool { return e.focused }

// Tag returns the application value attached with [Element.SetTag].
func (e *Element) Tag() any { return e.tag }

// SetTag attaches an application value to the element.
func (e *Element) SetTag(v any) *Element { e.tag = v; return e }

// --- style ---

// Style appends declarations to the element's inline style. The Style is
// only valid during the call. Errors from name-based declarations are kept
// for [Element.Err].
func (e *Element) Style(f func(*Style)) *Element {
	f(&e.inline)
	if e.err == nil {
		e.err = e.inline.err
	}
	return e
}

// BindStyle adds a style computed afresh on every [Tree.Update]; it is
// applied after the inline style.
func (e *Element) BindStyle(f func(*Style)) *Element { e.bound = append(e.bound, f); return e }

// Computed returns the element's resolved style as of the last Update (nil before the first).
func (e *Element) Computed() *ComputedStyle { return e.computed }

func (e *Element) chain(f func(s *Style)) *Element { return e.Style(f) }

// Width, Height, Size, Grow, Shrink, Basis, Gap, Margin, Padding, Background,
// TextColor, FontSize, Radius, Border and the other chaining setters declare
// inline style; each is shorthand for Style with the same-named method.

// Width sets the inline width.
func (e *Element) Width(l Length) *Element { return e.chain(func(s *Style) { s.Width(l) }) }

// Height sets the inline height.
func (e *Element) Height(l Length) *Element { return e.chain(func(s *Style) { s.Height(l) }) }

// Size sets the inline width and height.
func (e *Element) Size(w, h Length) *Element { return e.chain(func(s *Style) { s.Size(w, h) }) }

// MinWidth sets the inline min-width.
func (e *Element) MinWidth(l Length) *Element { return e.chain(func(s *Style) { s.MinWidth(l) }) }

// MaxWidth sets the inline max-width.
func (e *Element) MaxWidth(l Length) *Element { return e.chain(func(s *Style) { s.MaxWidth(l) }) }

// Grow sets flex-grow.
func (e *Element) Grow(v float64) *Element { return e.chain(func(s *Style) { s.Grow(v) }) }

// Shrink sets flex-shrink.
func (e *Element) Shrink(v float64) *Element { return e.chain(func(s *Style) { s.Shrink(v) }) }

// Basis sets flex-basis.
func (e *Element) Basis(l Length) *Element { return e.chain(func(s *Style) { s.Basis(l) }) }

// Gap sets the row and column gap.
func (e *Element) Gap(l Length) *Element { return e.chain(func(s *Style) { s.Gap(l) }) }

// Margin sets the margin from one, two (vertical, horizontal) or four (top, right, bottom, left) lengths.
func (e *Element) Margin(l ...Length) *Element { return e.chain(func(s *Style) { s.Margin(l...) }) }

// Padding sets the padding, with the same argument forms as Margin.
func (e *Element) Padding(l ...Length) *Element { return e.chain(func(s *Style) { s.Padding(l...) }) }

// Align sets align-items.
func (e *Element) Align(a Align) *Element { return e.chain(func(s *Style) { s.AlignItems(a) }) }

// AlignSelf sets align-self.
func (e *Element) AlignSelf(a Align) *Element { return e.chain(func(s *Style) { s.AlignSelf(a) }) }

// Justify sets justify-content.
func (e *Element) Justify(a Align) *Element { return e.chain(func(s *Style) { s.JustifyContent(a) }) }

// Wrap turns flex-wrap on.
func (e *Element) Wrap() *Element { return e.chain(func(s *Style) { s.Wrap(WrapLines) }) }

// Column sets flex-direction to column.
func (e *Element) Column() *Element { return e.chain(func(s *Style) { s.Direction(DirectionColumn) }) }

// Row sets flex-direction to row.
func (e *Element) Row() *Element { return e.chain(func(s *Style) { s.Direction(DirectionRow) }) }

// Background sets the background colour.
func (e *Element) Background(c Color) *Element { return e.chain(func(s *Style) { s.Background(c) }) }

// Border sets the border width and colour.
func (e *Element) Border(w Length, c Color) *Element {
	return e.chain(func(s *Style) { s.Border(w, c) })
}

// Radius sets the corner radius.
func (e *Element) Radius(l ...Length) *Element { return e.chain(func(s *Style) { s.Radius(l...) }) }

// TextColor sets the text colour.
func (e *Element) TextColor(c Color) *Element { return e.chain(func(s *Style) { s.TextColor(c) }) }

// FontSize sets the font size.
func (e *Element) FontSize(l Length) *Element { return e.chain(func(s *Style) { s.FontSize(l) }) }

// Overflow sets overflow (one value for both axes, or x then y).
func (e *Element) Overflow(m ...OverflowMode) *Element {
	return e.chain(func(s *Style) { s.Overflow(m...) })
}

// Anchor pins the element to a point of its parent or of the screen; see [Style.Anchor].
func (e *Element) Anchor(p AnchorPoint, x, y Length, toScreen bool) *Element {
	return e.chain(func(s *Style) { s.Anchor(p, x, y, toScreen) })
}

// --- bindings ---

// BindText sets the element's text from f on every Update.
func (e *Element) BindText(f func() string) *Element { e.bindText = f; return e }

// BindClass sets or clears a class from f on every Update.
func (e *Element) BindClass(name string, f func() bool) *Element {
	e.bindClass = append(e.bindClass, classBinding{name, f})
	return e
}

// BindEnabled sets the enabled flag from f on every Update.
func (e *Element) BindEnabled(f func() bool) *Element { e.bindEnabled = f; return e }

// BindVisible sets the visible flag from f on every Update.
func (e *Element) BindVisible(f func() bool) *Element { e.bindVisible = f; return e }

// OnUpdate registers f to run for the element on every Update, after bindings.
func (e *Element) OnUpdate(f func(*Element)) *Element { e.onUpdate = append(e.onUpdate, f); return e }

// BindChildren keeps one child per item of the list f returns, in order.
// build runs once per distinct item and the element it returns is reused
// while the item stays in the list, so state set on it survives
// reordering. Items must be distinct.
func BindChildren[T comparable](e *Element, items func() []T, build func(T) *Element) *Element {
	made := map[T]*Element{}
	e.sync = func() {
		list := items()
		next := make(map[T]*Element, len(list))
		kids := make([]*Element, 0, len(list))
		for _, it := range list {
			c, ok := next[it]
			if !ok {
				if c, ok = made[it]; !ok {
					c = build(it)
				}
				next[it] = c
			}
			kids = append(kids, c)
		}
		made = next
		if sameElements(e.children, kids) {
			return
		}
		_ = e.SetChildren(dedupe(kids))
	}
	return e
}

func sameElements(a, b []*Element) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func dedupe(l []*Element) []*Element {
	seen := map[*Element]bool{}
	out := l[:0:0]
	for _, c := range l {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// --- events ---

// On registers a handler for events of one kind that reach this element
// while bubbling from their target.
func (e *Element) On(kind EventKind, h Handler) *Element {
	e.handlers = append(e.handlers, handlerEntry{kind, h})
	return e
}

// OnClick registers f to run when the element is clicked (pointer down and
// up on it), or activated from the keyboard while focused. A click handler
// consumes the click.
func (e *Element) OnClick(f func()) *Element { e.onClick = append(e.onClick, f); return e }

// OnFocus registers f to run when the element gains focus.
func (e *Element) OnFocus(f func()) *Element { e.onFocus = append(e.onFocus, f); return e }

// OnBlur registers f to run when the element loses focus.
func (e *Element) OnBlur(f func()) *Element { e.onBlur = append(e.onBlur, f); return e }

// OnPointerEnter registers f to run when the pointer enters the element.
func (e *Element) OnPointerEnter(f func()) *Element { e.onEnter = append(e.onEnter, f); return e }

// OnPointerLeave registers f to run when the pointer leaves the element.
func (e *Element) OnPointerLeave(f func()) *Element { e.onLeave = append(e.onLeave, f); return e }

// OnCancel registers f to run when a Cancel event (Escape) reaches the element.
func (e *Element) OnCancel(f func()) *Element { e.onCancel = append(e.onCancel, f); return e }

func (e *Element) run(fs []func()) {
	for _, f := range fs {
		f()
	}
}

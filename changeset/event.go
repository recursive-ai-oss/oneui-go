package changeset

// Modifiers is a bit set of the keyboard modifiers held during an event.
type Modifiers uint8

// The modifier bits.
const (
	ModShift Modifiers = 1 << iota
	ModControl
	ModAlt
	ModMeta
)

// Event is a DOM event reported by a sink. One struct carries every payload;
// a field irrelevant to the event's Type is zero. Handlers receive a pointer
// and may call [Event.StopPropagation] and [Event.PreventDefault].
//
// The payload by type: mouse events (click, mousedown, mouseup, mousemove,
// dblclick, contextmenu) use ClientX, ClientY, Button, Buttons, and wheel
// events DeltaX and DeltaY; keyboard
// events (keydown, keyup) use Key, Code, Repeat; input and change use Value
// and Checked; focus, blur, focusin and focusout use RelatedTarget. Modifiers
// applies to mouse and keyboard events.
type Event struct {
	Type          string
	Target        NodeID // the node the event was raised at
	CurrentTarget NodeID // the node whose listener is running
	RelatedTarget NodeID
	ClientX       float64
	ClientY       float64
	Button        int
	Buttons       int
	DeltaX        float64 // wheel events: horizontal scroll delta, CSS px
	DeltaY        float64 // wheel events: vertical scroll delta, CSS px
	Key           string  // KeyboardEvent.key, e.g. "Enter", " ", "a"
	Code          string  // KeyboardEvent.code
	Repeat        bool
	Modifiers     Modifiers
	Value         string // the control's value after an input or change
	Checked       bool
	InnerWidth    float64 // resize on the window: the viewport's width, CSS px
	InnerHeight   float64 // resize on the window: the viewport's height, CSS px
	Hidden        bool    // visibilitychange: the page is hidden

	stopped   bool
	prevented bool
}

// Bubbles reports whether events of this type bubble, per the UI Events
// specification: focus, blur and invalid do not, and neither does scroll on an element
// (CSSOM View); focusin, focusout and everything else this protocol carries do.
func (e *Event) Bubbles() bool { return !BubblesNot(e.Type) }

// BubblesNot reports whether DOM event type typ is one that does not bubble
// (focus, blur, invalid and scroll). It takes the type only, so it answers for
// an element: a scroll of the document, which does bubble to the window, cannot
// be told apart.
func BubblesNot(typ string) bool {
	return typ == "focus" || typ == "blur" || typ == "invalid" || typ == "scroll"
}

// StopPropagation stops the event from reaching listeners on nodes further up
// its path. Listeners on the current node still run.
func (e *Event) StopPropagation() { e.stopped = true }

// PropagationStopped reports whether StopPropagation was called.
func (e *Event) PropagationStopped() bool { return e.stopped }

// PreventDefault cancels the browser or document default action of the event
// (a click's toggle, Enter activating a button, Tab moving focus).
func (e *Event) PreventDefault() { e.prevented = true }

// DefaultPrevented reports whether PreventDefault was called.
func (e *Event) DefaultPrevented() bool { return e.prevented }

// Rect is a box in CSS pixels, viewport coordinates (CSSOM View's DOMRect).
type Rect struct{ X, Y, W, H float64 }

// Left returns the x of the left edge.
func (r Rect) Left() float64 { return r.X }

// Top returns the y of the top edge.
func (r Rect) Top() float64 { return r.Y }

// Right returns the x of the right edge.
func (r Rect) Right() float64 { return r.X + r.W }

// Bottom returns the y of the bottom edge.
func (r Rect) Bottom() float64 { return r.Y + r.H }

// Size is a width and height in CSS pixels.
type Size struct{ W, H float64 }

// ScrollMetrics are an element's scroll offsets and extents (CSSOM View).
type ScrollMetrics struct {
	ScrollLeft, ScrollTop     float64
	ScrollWidth, ScrollHeight float64
	ClientWidth, ClientHeight float64
}

// Queries is the optional interface of a sink that can answer questions about
// the document it holds, as of the last applied set, laying out first when
// stale. An unknown node gets the "none" answer, never an error. None of it
// travels through the change-set protocol.
type Queries interface {
	// BoundingClientRect is the border box of n in viewport coordinates;
	// ok is false for an element with no box (unknown, detached,
	// display: none).
	BoundingClientRect(n NodeID) (r Rect, ok bool)
	// ViewportSize is innerWidth and innerHeight.
	ViewportSize() Size
	// ScrollMetrics reports n's metrics; ok is false when it has none.
	ScrollMetrics(n NodeID) (m ScrollMetrics, ok bool)
	// TabbableNodes lists the elements inside root that Tab reaches, in
	// sequential focus order: positive tabindex ascending, then tree order.
	TabbableNodes(root NodeID) []NodeID
	// ActiveElement is document.activeElement, or 0 for none.
	ActiveElement() NodeID
	// Contains is Node.contains: ancestor contains n, inclusive.
	Contains(ancestor, n NodeID) bool
	// IsInert reports whether n or an ancestor has the inert attribute.
	IsInert(n NodeID) bool
}

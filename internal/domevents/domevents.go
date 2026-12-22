// Package domevents is the table of the DOM events a component can listen for:
// the payload each one carries, whether it bubbles and can be canceled, and
// which events the window and the document add to the elements'. The compiler
// checks templates against it and the runtime dispatches by it.
//
// The names are the event index of the HTML Standard with the events of UI
// Events, Pointer Events, Touch Events, Input Events, the Clipboard API, the
// Selection API, CSS animations and transitions, Fullscreen and
// Picture-in-Picture.
package domevents

import "strings"

// The payload names. A handler's parameter is spelled with one of them, as an
// alias of the one event type.
const (
	Plain            = "DomEvent"
	Mouse            = "MouseEvent"
	Pointer          = "PointerEvent"
	Wheel            = "WheelEvent"
	Keyboard         = "KeyboardEvent"
	Input            = "InputEvent"
	Composition      = "CompositionEvent"
	Clipboard        = "ClipboardEvent"
	Drag             = "DragEvent"
	Touch            = "TouchEvent"
	Focus            = "FocusEvent"
	Resize           = "ResizeEvent"
	VisibilityChange = "VisibilityChangeEvent"
)

// Info describes one event type.
type Info struct {
	Payload    string
	Bubbles    bool
	Cancelable bool
}

const (
	bubbles = 1 << iota
	cancelable
	both = bubbles | cancelable
)

// Element holds the events an element can be listened for. The window and the
// document carry all of them too.
var Element = map[string]Info{}

// Window and Document hold the events only the window or the document has, and
// the payload they have there when it differs from an element's.
var (
	Window   = map[string]Info{}
	Document = map[string]Info{}
)

func add(m map[string]Info, payload string, flags int, names string) {
	for _, n := range strings.Fields(names) {
		m[n] = Info{payload, flags&bubbles != 0, flags&cancelable != 0}
	}
}

func init() {
	e := Element
	add(e, Mouse, both, "click dblclick auxclick contextmenu mousedown mouseup mousemove mouseover mouseout")
	add(e, Mouse, 0, "mouseenter mouseleave")
	add(e, Pointer, both, "pointerdown pointerup pointermove pointerover pointerout")
	add(e, Pointer, bubbles, "pointercancel gotpointercapture lostpointercapture")
	add(e, Pointer, 0, "pointerenter pointerleave")
	add(e, Wheel, both, "wheel")
	add(e, Keyboard, both, "keydown keyup keypress")
	add(e, Input, both, "beforeinput")
	add(e, Input, bubbles, "input change")
	add(e, Composition, both, "compositionstart")
	add(e, Composition, bubbles, "compositionupdate compositionend")
	add(e, Clipboard, both, "copy cut paste")
	add(e, Drag, both, "dragstart drag dragenter dragover drop")
	add(e, Drag, bubbles, "dragleave dragend")
	add(e, Touch, both, "touchstart touchmove touchend")
	add(e, Touch, bubbles, "touchcancel")
	add(e, Focus, 0, "focus blur")
	add(e, Focus, bubbles, "focusin focusout")

	add(e, Plain, both, "submit reset selectstart")
	// Selection API: selectionchange bubbles when fired at an element.
	add(e, Plain, bubbles, "selectionchange")
	add(e, Plain, bubbles, `select slotchange formdata beforematch fullscreenchange fullscreenerror
		enterpictureinpicture leavepictureinpicture securitypolicyviolation
		animationstart animationiteration animationend animationcancel
		transitionrun transitionstart transitionend transitioncancel`)
	add(e, Plain, cancelable, "cancel beforetoggle invalid contextlost command")
	add(e, Plain, 0, "scroll scrollend load error toggle close cuechange contextrestored resize")
	// Media elements (HTML, media events) and text tracks.
	add(e, Plain, 0, `abort canplay canplaythrough durationchange emptied ended loadeddata loadedmetadata
		loadstart pause play playing progress ratechange seeked seeking stalled suspend timeupdate
		volumechange waiting`)

	add(Window, Resize, 0, "resize")
	add(Window, Plain, 0, `afterprint beforeprint hashchange languagechange message messageerror offline
		online pagehide pagereveal pageshow pageswap popstate rejectionhandled storage unload`)
	add(Window, Plain, cancelable, "beforeunload unhandledrejection")
	add(Window, VisibilityChange, bubbles, "visibilitychange")

	add(Document, VisibilityChange, bubbles, "visibilitychange")
	add(Document, Plain, bubbles, "DOMContentLoaded fullscreenchange fullscreenerror")
	add(Document, Plain, 0, "readystatechange")
}

// Lookup returns the event of type name as heard on target: "window",
// "document", or anything else for an element.
func Lookup(target, name string) (Info, bool) {
	var own map[string]Info
	switch target {
	case "window":
		own = Window
	case "document":
		own = Document
	}
	if i, ok := own[name]; ok {
		return i, true
	}
	i, ok := Element[name]
	return i, ok
}

// Accepts reports whether a handler whose parameter type is spelled param may
// take an event with the given payload: the payload's own name, the name of a
// base of it, or the plain event's.
func Accepts(payload, param string) bool {
	switch param {
	case payload, Plain, "Event":
		return true
	case Mouse:
		return payload == Pointer || payload == Wheel || payload == Drag
	}
	return false
}

// Bubbles reports whether events of type name bubble from an element or the
// document. A name neither table holds does: a custom element's own event, or a
// name such as "message" that only the window has, above which there is
// nothing. A type that bubbles on the document only, such as visibilitychange,
// counts as bubbling.
func Bubbles(name string) bool {
	if i, ok := Element[name]; ok {
		return i.Bubbles
	}
	if i, ok := Document[name]; ok {
		return i.Bubbles
	}
	return true
}

// Cancelable reports whether preventing the default action of an event of type
// name means anything. A name the table does not hold is cancelable.
func Cancelable(name string) bool {
	if i, ok := Element[name]; ok {
		return i.Cancelable
	}
	if i, ok := Document[name]; ok {
		return i.Cancelable
	}
	if i, ok := Window[name]; ok {
		return i.Cancelable
	}
	return true
}

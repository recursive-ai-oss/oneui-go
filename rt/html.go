package rt

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"recursiveai.org/go/oneui"
)

// HTML is the writer behind the RenderHTML method generated for each component. It buffers markup,
// escapes bound values and keeps the first write error. It is an io.Writer so that a component
// rendered inside another is handed the same HTML and writes into the same buffer.
//
// An HTML is valid only between the [NewHTML] that returned it with outer true and the matching
// [HTML.Close]; do not keep it, share it between goroutines or wrap it in another writer (a wrapper
// is not recognised as a nested render and the child would flush on its own). Its buffers come from
// a pool, so concurrent renders of different components are safe.
type HTML struct {
	w   io.Writer
	buf []byte
	err error

	cls    []string
	target *Target // the forward-attrs element being collected
	style  int     // 0 closed, 1 open and empty, 2 open with declarations
}

var htmlPool = sync.Pool{New: func() any { return &HTML{buf: make([]byte, 0, 16<<10)} }}

// flushAt is the size at which the buffer is handed to the underlying writer.
const flushAt = 64 << 10

// NewHTML returns the HTML to render into w. When w is itself an *HTML (a component rendering a
// child), that one is returned with outer false, and the caller leaves flushing to whoever made it.
// Otherwise outer is true and the caller ends with [HTML.Close].
func NewHTML(w io.Writer) (h *HTML, outer bool) {
	if h, ok := w.(*HTML); ok {
		return h, false
	}
	h = htmlPool.Get().(*HTML)
	h.w, h.buf, h.err = w, h.buf[:0], nil
	return h, true
}

// Close writes what is buffered and returns the first error of the render. The HTML must not be
// used afterwards.
func (h *HTML) Close() error {
	h.flush()
	err := h.err
	h.w, h.err = nil, nil
	if cap(h.buf) <= 1<<20 { // do not keep a huge page's buffer
		htmlPool.Put(h)
	}
	return err
}

func (h *HTML) flush() {
	if len(h.buf) == 0 {
		return
	}
	if h.err == nil {
		_, h.err = h.w.Write(h.buf)
	}
	h.buf = h.buf[:0]
}

func (h *HTML) room() {
	if len(h.buf) >= flushAt {
		h.flush()
	}
}

// Write implements io.Writer for nested rendering: p is trusted markup. It is for the generated
// RenderHTML of a child component; see the lifetime rules on [HTML].
func (h *HTML) Write(p []byte) (int, error) {
	h.buf = append(h.buf, p...)
	h.room()
	return len(p), nil
}

// Raw writes trusted markup: literal template text the generator already escaped.
func (h *HTML) Raw(s string) {
	h.buf = append(h.buf, s...)
	h.room()
}

// Text writes s as character data: & < > are escaped (HTML Standard, "Serializing HTML fragments",
// escaping a string), except that U+00A0 is written as the character and not as &nbsp;.
func (h *HTML) Text(s string) {
	start := 0
	for i := 0; i < len(s); i++ {
		var rep string
		switch s[i] {
		case '&':
			rep = "&amp;"
		case '<':
			rep = "&lt;"
		case '>':
			rep = "&gt;"
		default:
			continue
		}
		h.buf = append(h.buf, s[start:i]...)
		h.buf = append(h.buf, rep...)
		start = i + 1
	}
	h.buf = append(h.buf, s[start:]...)
	h.room()
}

// Attr writes s as the value of an attribute in double quotes: & " < are escaped (the same
// section, attribute mode), and U+00A0 is written as the character.
func (h *HTML) Attr(s string) {
	start := 0
	for i := 0; i < len(s); i++ {
		var rep string
		switch s[i] {
		case '&':
			rep = "&amp;"
		case '"':
			rep = "&quot;"
		case '<':
			rep = "&lt;"
		default:
			continue
		}
		h.buf = append(h.buf, s[start:i]...)
		h.buf = append(h.buf, rep...)
		start = i + 1
	}
	h.buf = append(h.buf, s[start:]...)
	h.room()
}

// Int writes n in decimal.
func (h *HTML) Int(n int) {
	h.buf = strconv.AppendInt(h.buf, int64(n), 10)
	h.room()
}

// Bool writes "true" or "false".
func (h *HTML) Bool(b bool) {
	h.buf = strconv.AppendBool(h.buf, b)
}

// ClassOpen starts collecting the class tokens of an element.
func (h *HTML) ClassOpen() { h.cls = h.cls[:0] }

// ClassValue adds the tokens of a class attribute value, split on ASCII whitespace.
func (h *HTML) ClassValue(s string) {
	start := -1
	for i := 0; i <= len(s); i++ {
		sp := i == len(s) || s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f'
		if sp {
			if start >= 0 {
				h.cls = append(h.cls, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
}

// ClassOn adds a class unless the element has it.
func (h *HTML) ClassOn(name string) {
	for _, c := range h.cls {
		if c == name {
			return
		}
	}
	h.cls = append(h.cls, name)
}

// ClassClose writes the class attribute when there is any token.
func (h *HTML) ClassClose() {
	if len(h.cls) == 0 {
		return
	}
	h.Raw(` class="`)
	for i, c := range h.cls {
		if i > 0 {
			h.Raw(" ")
		}
		h.Attr(c)
	}
	h.Raw(`"`)
	h.cls = h.cls[:0]
}

// StyleOpen starts the style attribute of an element; it is written by the first declaration.
func (h *HTML) StyleOpen() { h.style = 1 }

// StyleDecl writes one declaration, in the order the generator sorted them.
func (h *HTML) StyleDecl(prop, value string) {
	if h.style == 1 {
		h.Raw(` style="`)
	} else {
		h.Raw("; ")
	}
	h.style = 2
	h.Attr(prop)
	h.Raw(": ")
	h.Attr(value)
}

// StyleClose ends the style attribute if any declaration opened it.
func (h *HTML) StyleClose() {
	if h.style == 2 {
		h.Raw(`"`)
	}
	h.style = 0
}

// HTMLSlots is the content a parent passes into the slots of a child it renders.
type HTMLSlots map[string]func(*HTML)

// SetHTMLSlots stores slot content for the child about to be rendered.
func SetHTMLSlots(child interface{ SetHTMLSlots(any) }, slots HTMLSlots) { child.SetHTMLSlots(slots) }

// Slot renders the content the parent passed for the named slot, or fallback when it passed none.
func (h *HTML) Slot(c interface{ HTMLSlots() any }, name string, fallback func()) {
	if s, ok := c.HTMLSlots().(HTMLSlots); ok {
		if fill, ok := s[name]; ok {
			fill(h)
			return
		}
	}
	fallback()
}

// RenderChild renders a child component into h. A component without a RenderHTML method (a
// hand-written one) fails the render with [oneui.ErrNotRenderable].
func RenderChild(h *HTML, child any) {
	r, ok := child.(oneui.HTMLRenderer)
	if !ok {
		if h.err == nil {
			h.err = fmt.Errorf("oneui: %T: %w", child, oneui.ErrNotRenderable)
		}
		return
	}
	if err := r.RenderHTML(h); err != nil && h.err == nil {
		h.err = err
	}
}

// Target collects the attributes of a forward-attrs element, its own and the ones a caller
// writes on the component tag, before they are written. It serialises as the reference document
// does after a mount: class, the other attributes by name, style by property, then the values of
// two-way bindings.
type Target struct {
	classes                []string
	attrs, styles          map[string]string
	forwardsValue, checked bool
	// owned holds what the caller writes, while the component writes its own.
	owned HTMLSlots
	value string
}

// Class adds the tokens of a class attribute value.
func (t *Target) Class(list string) {
	for _, c := range strings.Fields(list) {
		t.ClassOn(c)
	}
}

// ClassOn adds a class unless the element has it.
func (t *Target) ClassOn(name string) {
	if !slices.Contains(t.classes, name) {
		t.classes = append(t.classes, name)
	}
}

func put(m *map[string]string, k, v string) {
	if *m == nil {
		*m = map[string]string{}
	}
	(*m)[k] = v
}

// Attr sets an attribute; a later call replaces the value.
func (t *Target) Attr(name, value string) {
	if !t.owns(ForwardAttr(name)) {
		put(&t.attrs, name, value)
	}
}

func (t *Target) owns(mark string) bool {
	_, ok := t.owned[mark]
	return ok
}

// Style sets an inline style property.
func (t *Target) Style(prop, value string) {
	if !t.owns(ForwardStyle(prop)) {
		put(&t.styles, prop, value)
	}
}

// Checked sets the value of a bind:checked.
func (t *Target) Checked(v bool) {
	if !t.owns(ForwardAttr("checked")) {
		t.checked = v
	}
}

// Value sets the value of a bind:value.
func (t *Target) Value(v string) {
	if !t.owns(ForwardAttr("value")) {
		t.forwardsValue, t.value = true, v
	}
}

// Bound returns the value set by [Target.Value]: the content of a textarea.
func (t *Target) Bound() (string, bool) { return t.value, t.forwardsValue }

// Write writes the collected attributes of a tag element into h, inside its start tag.
func (t *Target) Write(h *HTML, tag string) {
	h.ClassOpen()
	for _, c := range t.classes {
		h.ClassOn(c)
	}
	h.ClassClose()
	for _, k := range slices.Sorted(maps.Keys(t.attrs)) {
		h.Raw(" " + k + `="`)
		h.Attr(t.attrs[k])
		h.Raw(`"`)
	}
	h.StyleOpen()
	for _, k := range slices.Sorted(maps.Keys(t.styles)) {
		h.StyleDecl(k, t.styles[k])
	}
	h.StyleClose()
	if t.checked {
		h.Raw(" checked")
	}
	if t.forwardsValue && tag != "textarea" && tag != "select" {
		h.Raw(` value="`)
		h.Attr(t.value)
		h.Raw(`"`)
	}
}

// NewTarget returns the collector for the forward-attrs element of c. Until
// [HTML.Forward] it leaves out what the parent writes itself.
func (h *HTML) NewTarget(c interface{ HTMLSlots() any }) *Target {
	s, _ := c.HTMLSlots().(HTMLSlots)
	return &Target{owned: s}
}

// Forward adds to t what the parent of c wrote on its tag.
func (h *HTML) Forward(c interface{ HTMLSlots() any }, t *Target) {
	t.owned = nil
	if s, ok := c.HTMLSlots().(HTMLSlots); ok {
		if fill := s[ForwardSlot]; fill != nil {
			h.target = t
			fill(h)
			h.target = nil
		}
	}
}

// Target is the element a fill of [ForwardSlot] adds to.
func (h *HTML) Target() *Target { return h.target }

package kit

import (
	"math"
	"strings"
	"unicode"

	"recursiveai.org/go/oneui/ui"
)

// TextInputOptions configures a [TextInput]. Every field is optional.
type TextInputOptions struct {
	// ID names the element; its parts are "<ID>/viewport", "<ID>/text",
	// "<ID>/hint", "<ID>/selection" and "<ID>/caret".
	ID string
	// Get returns the field's text. When nil the field keeps its own text.
	Get func() string
	// Set is called with the new text after every edit that changes it.
	Set func(string)
	// Placeholder is shown, muted, while the field is empty.
	Placeholder string
	// Password shows bullets instead of the text, blanks the element's value
	// and never copies or cuts to the clipboard.
	Password bool
	// MaxLength is the most grapheme clusters the field holds; 0 means no limit.
	MaxLength int
	// Validate, when set, sees the whole text an insertion would produce and
	// returns false to reject the insertion.
	Validate func(string) bool
	// OnSubmit is called with the text when Enter is pressed, after Set.
	OnSubmit func(string)
	// Clipboard is the field's clipboard. When nil the field uses its tree's
	// clipboard (see [Host.SetTreeClipboard]), then the host's ([WithClipboard]).
	Clipboard Clipboard
}

// TextInput is a single-line text field. Caret and selection are counted in
// runes of the text but always sit on grapheme-cluster boundaries, so a
// combining sequence, an emoji joined with ZWJ, a regional-indicator pair or
// CR LF is one step for the arrow keys, Backspace and Delete, and one unit
// of MaxLength.
//
// The element has kind "TextInput", role "textbox", takes focus and is the
// tree's text-input target while focused. Keys: Left and Right (with Shift
// to extend the selection, with Ctrl or Alt to move by word), Home and End,
// Backspace and Delete, Enter to submit, and Ctrl or Meta with A, C, X and
// V. Text arrives through TextInput events; Composition events show the
// pre-edit text at the caret until the committed text arrives. A TextInput
// is not safe for concurrent use.
type TextInput struct {
	o       TextInputOptions
	root    *ui.Element
	view    *ui.Element
	label   *ui.Element
	hint    *ui.Element
	selBox  *ui.Element
	caretEl *ui.Element

	own           string
	caret, anchor int // rune indices
	preedit       string
	scroll        float64
	dragging      bool
	lastTextStyle ui.TextStyle
	haveTextStyle bool
}

// NewTextInput builds a text field from the options.
func NewTextInput(o TextInputOptions) *TextInput {
	t := &TextInput{o: o}
	r := ui.NewElement("TextInput").SetRole("textbox").Focusable(true).Class(FocusableClass).SetAcceptsText(true)
	if o.ID != "" {
		r.Named(o.ID)
	}
	r.Row().Align(ui.AlignCenter)
	t.root = r
	name := func(part string) string {
		if o.ID == "" {
			return ""
		}
		return o.ID + "/" + part
	}
	t.view = ui.NewElement("Box").Named(name("viewport")).Class("viewport").Grow(1).Overflow(ui.OverflowHidden)
	t.view.Row().Align(ui.AlignCenter)
	t.label = ui.Label("").Named(name("text")).Class("text")
	t.label.Style(func(s *ui.Style) { s.WhiteSpace(ui.WhiteSpaceNoWrap).Shrink(0) })
	t.label.BindStyle(func(s *ui.Style) { s.MarginLeft(ui.Px(-t.scroll)) })
	t.label.BindText(t.display)
	t.hint = ui.Label(o.Placeholder).Named(name("hint")).Class("hint")
	t.hint.Style(func(s *ui.Style) { s.Position(ui.PositionAbsolute).Left(ui.Px(0)).PointerEvents(ui.PointerNone) })
	t.hint.BindVisible(func() bool { return t.text() == "" && t.preedit == "" && t.o.Placeholder != "" })
	t.selBox = ui.NewElement("Box").Named(name("selection")).Class("selection")
	t.selBox.Style(func(s *ui.Style) { s.Position(ui.PositionAbsolute).Top(ui.Px(0)).PointerEvents(ui.PointerNone) })
	t.selBox.BindVisible(func() bool { return t.hasSelection() })
	t.selBox.BindStyle(func(s *ui.Style) {
		a, b := t.selRange()
		x0, x1 := t.xOf(a), t.xOf(b)
		s.Left(ui.Px(x0 - t.scroll)).Width(ui.Px(x1 - x0)).Height(ui.Px(t.lineHeight()))
	})
	t.caretEl = ui.NewElement("Box").Named(name("caret")).Class("caret")
	t.caretEl.Style(func(s *ui.Style) {
		s.Position(ui.PositionAbsolute).Top(ui.Px(0)).Width(ui.Px(1)).PointerEvents(ui.PointerNone)
	})
	t.caretEl.BindVisible(func() bool { return t.root.IsFocused() })
	t.caretEl.BindStyle(func(s *ui.Style) { s.Left(ui.Px(t.CaretX() - t.scroll)).Height(ui.Px(t.lineHeight())) })
	_ = t.view.Add(t.selBox, t.label, t.hint, t.caretEl)
	_ = r.Add(t.view)

	r.SetValue(t.valueText())
	r.OnUpdate(func(*ui.Element) {
		t.clamp()
		t.root.SetValue(t.valueText())
		t.followCaret()
	})
	r.SetCaretArea(func() (ui.Rect, bool) { return t.CaretScreenRect(), true })
	r.On(ui.KeyDown, t.key)
	r.On(ui.TextInput, func(_ *ui.Element, ev *ui.Event) bool {
		t.preedit = ""
		t.insert(ev.Text)
		return true
	})
	r.On(ui.Composition, func(_ *ui.Element, ev *ui.Event) bool {
		t.preedit = ev.Text
		return true
	})
	r.On(ui.PointerDown, t.pointerDown)
	r.On(ui.PointerMove, func(_ *ui.Element, ev *ui.Event) bool {
		if !t.dragging {
			return false
		}
		t.caret = t.indexAt(ev.X)
		return true
	})
	r.On(ui.PointerUp, func(_ *ui.Element, ev *ui.Event) bool {
		if !t.dragging {
			return false
		}
		t.dragging = false
		if tr := t.root.Tree(); tr != nil && tr.PointerCaptor() == t.root {
			tr.ReleasePointer()
		}
		return true
	})
	r.OnBlur(func() { t.preedit = ""; t.dragging = false })
	return t
}

// TextField is shorthand for a [TextInput] over a getter and setter.
//
// Options read: [ID] and [Placeholder].
func TextField(get func() string, set func(string), opt ...Option) *TextInput {
	o := newOptions(opt)
	placeholder, id := o.placeholder, o.id
	return NewTextInput(TextInputOptions{ID: id, Get: get, Set: set, Placeholder: placeholder})
}

// Element returns the field's root element, to add to a tree.
func (t *TextInput) Element() *ui.Element { return t.root }

// FieldText returns the field's current text.
func (t *TextInput) FieldText() string { return t.text() }

// CaretIndex returns the caret's position in runes of the text.
func (t *TextInput) CaretIndex() int { t.clamp(); return t.caret }

// SelectionStart returns the rune index where the selection begins (the
// caret when nothing is selected).
func (t *TextInput) SelectionStart() int { a, _ := t.selRange(); return a }

// SelectionEnd returns the rune index where the selection ends.
func (t *TextInput) SelectionEnd() int { _, b := t.selRange(); return b }

// SelectedText returns the selected text, empty when nothing is selected.
func (t *TextInput) SelectedText() string {
	a, b := t.selRange()
	return string([]rune(t.text())[a:b])
}

// GraphemeCount returns the number of grapheme clusters in the text.
func (t *TextInput) GraphemeCount() int { return len(graphemeBreaks([]rune(t.text()))) - 1 }

// Preedit returns the composition text an input method is building, or "".
func (t *TextInput) Preedit() string { return t.preedit }

// Select selects the runes from a to b. The two may come in either order and
// are clamped to the text and moved to grapheme boundaries; the caret ends at
// the larger one.
func (t *TextInput) Select(a, b int) {
	r := []rune(t.text())
	if a > b {
		a, b = b, a
	}
	a, b = snapDown(r, clampInt(a, 0, len(r))), snapUp(r, clampInt(b, 0, len(r)))
	t.anchor, t.caret = a, b
}

// SelectAll selects the whole text.
func (t *TextInput) SelectAll() { t.Select(0, len([]rune(t.text()))) }

// Copy copies the selection to the clipboard. It does nothing without a
// selection, and never copies from a password field.
func (t *TextInput) Copy() {
	if t.o.Password || !t.hasSelection() {
		return
	}
	t.clipboard().SetText(t.SelectedText())
}

// Cut copies the selection and deletes it.
func (t *TextInput) Cut() {
	if t.o.Password || !t.hasSelection() {
		return
	}
	t.Copy()
	t.deleteSelection()
}

// Paste replaces the selection with the clipboard's text, subject to
// MaxLength and Validate. Line breaks are dropped. An empty clipboard changes
// nothing.
func (t *TextInput) Paste() {
	if s, ok := t.clipboard().Text(); ok {
		t.insert(s)
	}
}

// CaretX returns the caret's distance in pixels from the start of the text.
func (t *TextInput) CaretX() float64 { t.clamp(); return t.xOf(t.caret) }

// CaretScreenRect returns the caret rectangle in screen coordinates: one
// pixel wide and one line tall. Input methods place their candidate window
// beside it.
func (t *TextInput) CaretScreenRect() ui.Rect {
	b := t.label.AbsoluteBounds()
	return ui.Rect{X: b.X + t.CaretX(), Y: b.Y, W: 1, H: t.lineHeight()}
}

// --- model ---

func (t *TextInput) text() string {
	if t.o.Get != nil {
		return t.o.Get()
	}
	return t.own
}

func (t *TextInput) valueText() string {
	if t.o.Password {
		return ""
	}
	return t.text()
}

// display is the text the label shows: bullets for a password, and the
// composition text spliced in at the caret.
func (t *TextInput) display() string {
	r := []rune(t.text())
	if t.o.Password {
		n := len(graphemeBreaks(r)) - 1
		r = []rune(strings.Repeat("\u2022", n))
	}
	if t.preedit == "" {
		return string(r)
	}
	c := clampInt(t.caret, 0, len(r))
	return string(r[:c]) + t.preedit + string(r[c:])
}

func (t *TextInput) setText(s string) {
	if s == t.text() {
		return
	}
	if t.o.Get == nil {
		t.own = s
	}
	if t.o.Set != nil {
		t.o.Set(s)
	}
}

func (t *TextInput) clamp() {
	r := []rune(t.text())
	t.caret = snapDown(r, clampInt(t.caret, 0, len(r)))
	t.anchor = snapDown(r, clampInt(t.anchor, 0, len(r)))
}

func (t *TextInput) selRange() (int, int) {
	t.clamp()
	if t.anchor <= t.caret {
		return t.anchor, t.caret
	}
	return t.caret, t.anchor
}

func (t *TextInput) hasSelection() bool { a, b := t.selRange(); return a != b }

func (t *TextInput) clipboard() Clipboard { return clipboardFor(t.o.Clipboard, t.root.Tree()) }

func (t *TextInput) deleteSelection() {
	a, b := t.selRange()
	if a == b {
		return
	}
	r := []rune(t.text())
	t.setText(string(r[:a]) + string(r[b:]))
	t.caret, t.anchor = a, a
}

// insert replaces the selection with s, cut to what MaxLength leaves room
// for, unless Validate rejects the result.
func (t *TextInput) insert(s string) {
	s = strings.Map(func(c rune) rune {
		if c == '\r' || c == '\n' {
			return -1
		}
		return c
	}, s)
	if s == "" {
		return
	}
	r := []rune(t.text())
	a, b := t.selRange()
	rest := append(append([]rune{}, r[:a]...), r[b:]...)
	ins := []rune(s)
	if t.o.MaxLength > 0 {
		room := t.o.MaxLength - (len(graphemeBreaks(rest)) - 1)
		if room <= 0 {
			return
		}
		br := graphemeBreaks(ins)
		if n := len(br) - 1; n > room {
			ins = ins[:br[room]]
		}
	}
	next := string(rest[:a]) + string(ins) + string(rest[a:])
	if t.o.Validate != nil && !t.o.Validate(next) {
		return
	}
	t.setText(next)
	t.caret = a + len(ins)
	t.anchor = t.caret
}

// --- keys ---

func isLetter(key, want string) bool { return len(key) == 1 && strings.EqualFold(key, want) }

func (t *TextInput) key(_ *ui.Element, ev *ui.Event) bool {
	t.clamp()
	r := []rune(t.text())
	shift := ev.Mods&ui.ModShift != 0
	word := ev.Mods&(ui.ModCtrl|ui.ModAlt) != 0
	if ev.Mods&(ui.ModCtrl|ui.ModMeta) != 0 {
		switch {
		case isLetter(ev.Key, "a"):
			t.SelectAll()
			return true
		case isLetter(ev.Key, "c"):
			t.Copy()
			return true
		case isLetter(ev.Key, "x"):
			t.Cut()
			return true
		case isLetter(ev.Key, "v"):
			t.Paste()
			return true
		}
	}
	move := func(to int) {
		t.caret = to
		if !shift {
			t.anchor = to
		}
	}
	switch ev.Key {
	case "ArrowLeft":
		switch {
		case t.hasSelection() && !shift && !word:
			a, _ := t.selRange()
			move(a)
		case word:
			move(wordBefore(r, t.caret))
		default:
			move(prevBreak(r, t.caret))
		}
	case "ArrowRight":
		switch {
		case t.hasSelection() && !shift && !word:
			_, b := t.selRange()
			move(b)
		case word:
			move(wordAfter(r, t.caret))
		default:
			move(nextBreak(r, t.caret))
		}
	case "Home":
		move(0)
	case "End":
		move(len(r))
	case "Backspace":
		if !t.hasSelection() {
			t.anchor = prevBreak(r, t.caret)
			if word {
				t.anchor = wordBefore(r, t.caret)
			}
		}
		t.deleteSelection()
	case "Delete":
		if !t.hasSelection() {
			t.anchor = nextBreak(r, t.caret)
			if word {
				t.anchor = wordAfter(r, t.caret)
			}
		}
		t.deleteSelection()
	case "Enter":
		if t.o.OnSubmit != nil {
			t.o.OnSubmit(t.text())
		}
	default:
		return false
	}
	return true
}

// --- pointer ---

func (t *TextInput) pointerDown(_ *ui.Element, ev *ui.Event) bool {
	if ev.Button != 0 {
		return false
	}
	t.caret = t.indexAt(ev.X)
	t.anchor = t.caret
	if tr := t.root.Tree(); tr != nil {
		tr.CapturePointer(t.root)
		t.dragging = true
	}
	return true
}

// indexAt returns the grapheme boundary nearest to the screen x.
func (t *TextInput) indexAt(x float64) int {
	r := []rune(t.text())
	rel := x - t.label.AbsoluteBounds().X
	best, bestD := 0, -1.0
	for _, i := range graphemeBreaks(r) {
		d := t.xOf(i) - rel
		if d < 0 {
			d = -d
		}
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// --- geometry ---

func (t *TextInput) style() ui.TextStyle {
	if tr := t.label.Tree(); tr != nil && t.label.Computed() != nil {
		t.lastTextStyle = tr.TextStyleOf(t.label)
		t.haveTextStyle = true
	}
	if !t.haveTextStyle {
		return ui.TextStyle{Size: 14}
	}
	return t.lastTextStyle
}

func (t *TextInput) measurer() ui.TextMeasurer {
	if tr := t.root.Tree(); tr != nil {
		return tr.Measurer()
	}
	return ui.MonospaceMeasurer{}
}

func (t *TextInput) lineHeight() float64 {
	st := t.style()
	return t.measurer().Measure("M", &st, inf).Height
}

// xOf returns the pixel offset of rune index i in the displayed text.
func (t *TextInput) xOf(i int) float64 {
	d := []rune(t.display())
	if t.o.Password {
		// Bullets stand for graphemes, so map the rune index to a cluster count.
		r := []rune(t.text())
		i = countBreaksBefore(r, i)
	} else if t.preedit != "" && i > t.caret {
		i += len([]rune(t.preedit))
	}
	if i > len(d) {
		i = len(d)
	}
	if i <= 0 {
		return 0
	}
	st := t.style()
	return t.measurer().Measure(string(d[:i]), &st, inf).Width
}

// followCaret scrolls the text so the caret stays inside the viewport.
func (t *TextInput) followCaret() {
	w := t.view.Bounds().W
	if w <= 0 {
		return
	}
	cx := t.xOf(t.caret) + t.preeditWidth()
	total := t.xOf(len([]rune(t.text()))) + t.preeditWidth()
	switch {
	case cx-t.scroll > w-1:
		t.scroll = cx - w + 1
	case cx < t.scroll:
		t.scroll = cx
	}
	if t.scroll > total-w+1 {
		t.scroll = total - w + 1
	}
	if t.scroll < 0 || total <= w {
		t.scroll = 0
	}
}

func (t *TextInput) preeditWidth() float64 {
	if t.preedit == "" {
		return 0
	}
	st := t.style()
	return t.measurer().Measure(t.preedit, &st, inf).Width
}

// --- grapheme clusters (UAX #29, simplified to the rules text fields need) ---

type gcb uint8

const (
	gcbOther gcb = iota
	gcbCR
	gcbLF
	gcbControl
	gcbExtend
	gcbZWJ
	gcbRI
	gcbPrepend
	gcbSpacing
	gcbL
	gcbV
	gcbT
	gcbLV
	gcbLVT
	gcbPict
)

func classOf(r rune) gcb {
	switch {
	case r == '\r':
		return gcbCR
	case r == '\n':
		return gcbLF
	case r == 0x200D:
		return gcbZWJ
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return gcbRI
	case r >= 0x1F3FB && r <= 0x1F3FF, r == 0x200C, r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0020 && r <= 0xE007F:
		return gcbExtend
	case r >= 0x1100 && r <= 0x115F, r >= 0xA960 && r <= 0xA97C:
		return gcbL
	case r >= 0x1160 && r <= 0x11A7, r >= 0xD7B0 && r <= 0xD7C6:
		return gcbV
	case r >= 0x11A8 && r <= 0x11FF, r >= 0xD7CB && r <= 0xD7FB:
		return gcbT
	case r >= 0xAC00 && r <= 0xD7A3:
		if (r-0xAC00)%28 == 0 {
			return gcbLV
		}
		return gcbLVT
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r):
		return gcbExtend
	case unicode.Is(unicode.Mc, r):
		return gcbSpacing
	case r < 0x20 || (r >= 0x7F && r < 0xA0), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r), r == 0x200B, unicode.Is(unicode.Cf, r) && r != 0x200D && r != 0x200C:
		return gcbControl
	case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r == 0x00A9, r == 0x00AE, r == 0x203C, r == 0x2049, r == 0x2122, r >= 0x2190 && r <= 0x21FF, r >= 0x2B00 && r <= 0x2BFF:
		return gcbPict
	}
	return gcbOther
}

// noBreak reports whether there is no boundary between a and b; riRun is how
// many regional indicators precede b in an unbroken run, and zwjPict whether
// the sequence before a ZWJ was a pictograph.
func noBreak(a, b gcb, riRun int, pictZWJ bool) bool {
	switch {
	case a == gcbCR && b == gcbLF:
		return true
	case a == gcbCR || a == gcbLF || a == gcbControl, b == gcbCR || b == gcbLF || b == gcbControl:
		return false
	case b == gcbExtend || b == gcbZWJ || b == gcbSpacing:
		return true
	case a == gcbPrepend:
		return true
	case a == gcbZWJ && b == gcbPict && pictZWJ:
		return true
	case a == gcbRI && b == gcbRI:
		return riRun%2 == 1
	case a == gcbL && (b == gcbL || b == gcbV || b == gcbLV || b == gcbLVT):
		return true
	case (a == gcbLV || a == gcbV) && (b == gcbV || b == gcbT):
		return true
	case (a == gcbLVT || a == gcbT) && b == gcbT:
		return true
	}
	return false
}

// graphemeBreaks returns the boundaries of the text's clusters as rune
// indices: always 0 first and len(r) last.
func graphemeBreaks(r []rune) []int {
	out := make([]int, 1, len(r)+1)
	if len(r) == 0 {
		return out
	}
	prev := classOf(r[0])
	ri := 0
	if prev == gcbRI {
		ri = 1
	}
	pictRun := prev == gcbPict // a pictograph, possibly followed by extenders, ends here
	pictZWJ := false
	for i := 1; i < len(r); i++ {
		c := classOf(r[i])
		if !noBreak(prev, c, ri, pictZWJ) {
			out = append(out, i)
		}
		switch {
		case c == gcbRI:
			if prev == gcbRI && ri%2 == 1 {
				ri++
			} else {
				ri = 1
			}
		default:
			ri = 0
		}
		pictZWJ = c == gcbZWJ && pictRun
		switch c {
		case gcbPict:
			pictRun = true
		case gcbExtend, gcbZWJ:
		default:
			pictRun = false
		}
		prev = c
	}
	return append(out, len(r))
}

func nextBreak(r []rune, i int) int {
	for _, b := range graphemeBreaks(r) {
		if b > i {
			return b
		}
	}
	return len(r)
}

func prevBreak(r []rune, i int) int {
	best := 0
	for _, b := range graphemeBreaks(r) {
		if b >= i {
			break
		}
		best = b
	}
	return best
}

func snapDown(r []rune, i int) int {
	best := 0
	for _, b := range graphemeBreaks(r) {
		if b > i {
			break
		}
		best = b
	}
	return best
}

func snapUp(r []rune, i int) int {
	for _, b := range graphemeBreaks(r) {
		if b >= i {
			return b
		}
	}
	return len(r)
}

// countBreaksBefore returns how many clusters end at or before rune index i.
func countBreaksBefore(r []rune, i int) int {
	n := 0
	for _, b := range graphemeBreaks(r)[1:] {
		if b > i {
			break
		}
		n++
	}
	return n
}

func isWordRune(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' }

func wordBefore(r []rune, i int) int {
	for i > 0 && !isWordRune(r[i-1]) {
		i--
	}
	for i > 0 && isWordRune(r[i-1]) {
		i--
	}
	return snapDown(r, i)
}

func wordAfter(r []rune, i int) int {
	for i < len(r) && !isWordRune(r[i]) {
		i++
	}
	for i < len(r) && isWordRune(r[i]) {
		i++
	}
	return snapUp(r, i)
}

func clampInt(v, lo, hi int) int { return max(lo, min(v, hi)) }

var inf = math.Inf(1)

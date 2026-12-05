package kit

import (
	"fmt"
	"math"
	"strings"

	"recursiveai.org/go/oneui/ui"
)

// ButtonKind is the visual variant of a button; it adds a class of its name.
type ButtonKind uint8

// Button kinds.
const (
	ButtonNormal ButtonKind = iota
	ButtonPrimary
	ButtonDanger
	ButtonFlat
)

var buttonKindNames = []string{"Normal", "Primary", "Danger", "Flat"}

// String returns the kind's name.
func (k ButtonKind) String() string {
	if int(k) < len(buttonKindNames) {
		return buttonKindNames[k]
	}
	return "ButtonKind(?)"
}

// ParseButtonKind parses a kind name, ignoring case.
func ParseButtonKind(s string) (ButtonKind, error) {
	for i, n := range buttonKindNames {
		if strings.EqualFold(n, s) {
			return ButtonKind(i), nil
		}
	}
	return 0, fmt.Errorf("%w: button kind %q", ui.ErrInvalidArgument, s)
}

func control(kind, id string, role string) *ui.Element {
	e := ui.NewElement(kind).SetRole(role).Focusable(true).Class(FocusableClass)
	if id != "" {
		e.Named(id)
	}
	return e
}

func (k ButtonKind) apply(e *ui.Element) {
	switch k {
	case ButtonPrimary:
		e.Class("primary")
	case ButtonDanger:
		e.Class("danger")
	case ButtonFlat:
		e.Class("flat")
	}
}

// Button returns a button with a text label. onClick runs when it is clicked
// or activated with Enter, Space or the activate action; it may be nil. The
// element has kind "Button", role "button", the classes "kit-focusable" and
// the kind's name (none for [ButtonNormal]), and its value is the label.
//
// Options read: [ID] and [Kind].
func Button(text string, onClick func(), opt ...Option) *ui.Element {
	o := newOptions(opt)
	id, kind := o.id, o.kind
	e := control("Button", id, "button")
	kind.apply(e)
	_ = e.Add(ui.Label(text))
	e.SetValue(text)
	if onClick != nil {
		e.OnClick(onClick)
	}
	return e
}

// ButtonFunc is like [Button] with a label read afresh on every Update.
//
// Options read: [ID] and [Kind].
func ButtonFunc(label func() string, onClick func(), opt ...Option) *ui.Element {
	o := newOptions(opt)
	id, kind := o.id, o.kind
	e := control("Button", id, "button")
	kind.apply(e)
	l := ui.Label("").BindText(label)
	_ = e.Add(l)
	e.SetValue(label())
	l.SetText(e.Value())
	e.OnUpdate(func(el *ui.Element) { el.SetValue(label()) })
	if onClick != nil {
		e.OnClick(onClick)
	}
	return e
}

// ToggleButton returns a button that shows a boolean. get is read on every
// Update; a click calls set with the opposite value. While on it has the
// class "pressed" and Toggled reports true.
//
// Options read: [ID] and [Kind].
func ToggleButton(text string, get func() bool, set func(bool), opt ...Option) *ui.Element {
	e := Button(text, nil, opt...)
	refresh := func(el *ui.Element) {
		on := get()
		el.SetClass("pressed", on)
		el.SetToggled(&on)
	}
	refresh(e)
	e.OnUpdate(refresh)
	e.OnClick(func() { set(!get()); refresh(e) })
	return e
}

// Toggle returns a labelled checkbox: kind "Toggle", role "checkbox", class
// "checked" while on, and a value of "true" or "false".
//
// Options read: [ID].
func Toggle(label string, get func() bool, set func(bool), opt ...Option) *ui.Element {
	id := newOptions(opt).id
	e := control("Toggle", id, "checkbox")
	box := ui.NewElement("Box").Class("box")
	_ = box.Add(ui.NewElement("Box").Class("mark"))
	_ = e.Add(box, ui.Label(label))
	refresh := func(el *ui.Element) {
		on := get()
		el.SetClass("checked", on)
		el.SetValue(fmt.Sprint(on))
		el.SetToggled(&on)
	}
	refresh(e)
	e.OnUpdate(refresh)
	e.OnClick(func() { set(!get()); refresh(e) })
	return e
}

// Choice is one option of a radio group or dropdown.
type Choice[T comparable] struct {
	Value T
	Label string
}

// RadioGroup returns a group of radio options; the option whose value get
// returns is selected and is the only one that takes Tab focus. Arrow keys
// along the group's axis (Down and Up, or Right and Left when horizontal)
// select and focus the neighbouring option. Options have the ids "<id>/<i>".
//
// Options read: [ID] and [Horizontal].
func RadioGroup[T comparable](choices []Choice[T], get func() T, set func(T), opt ...Option) *ui.Element {
	o := newOptions(opt)
	id, horizontal := o.id, o.horizontal
	g := ui.NewElement("RadioGroup").SetRole("radiogroup")
	if id != "" {
		g.Named(id)
	}
	if horizontal {
		g.Row()
	} else {
		g.Column()
	}
	var opts []*ui.Element
	selected := func() int {
		cur := get()
		for i, c := range choices {
			if c.Value == cur {
				return i
			}
		}
		return -1
	}
	prev, next := "ArrowUp", "ArrowDown"
	if horizontal {
		prev, next = "ArrowLeft", "ArrowRight"
	}
	for i, c := range choices {
		o := control("Radio", fmt.Sprintf("%s/%d", id, i), "radio")
		_ = o.Add(ui.NewElement("Box").Class("dot"), ui.Label(c.Label))
		o.SetValue(c.Label)
		o.OnClick(func() { set(c.Value) })
		o.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
			j := i
			switch ev.Key {
			case prev:
				j--
			case next:
				j++
			default:
				return false
			}
			if j < 0 || j >= len(opts) {
				return false
			}
			set(choices[j].Value)
			opts[j].Focusable(true)
			if t := o.Tree(); t != nil {
				t.Focus(opts[j])
			}
			return true
		})
		opts = append(opts, o)
		_ = g.Add(o)
	}
	g.OnUpdate(func(*ui.Element) {
		sel := selected()
		if sel < 0 && len(opts) > 0 {
			sel = 0
		}
		for i, o := range opts {
			o.SetClass("checked", i == selected())
			o.Focusable(i == sel)
		}
	})
	return g
}

// Number is the numeric types a [Slider] works on.
type Number interface{ ~int | ~float64 }

func snapTo[T Number](v, lo, hi, step T) T {
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	if step > 0 {
		v = lo + T(math.Round(float64(v-lo)/float64(step)))*step
		if v > hi {
			v = hi
		}
	}
	return v
}

// Slider returns a horizontal slider over [min, max] in steps of step, with
// the parts "<id>/track", "<id>/fill", "<id>/thumb" and, when showValue,
// "<id>/value". Left and Right change the value by a step, PageUp and
// PageDown by ten steps, Home and End jump to the ends; the pointer sets the
// value from its position on the track. set runs only when the value
// changes. Role "slider"; the element's value is the number as text.
//
// Options read: [ID] and [ShowValue].
func Slider[T Number](get func() T, set func(T), min, max, step T, opt ...Option) *ui.Element {
	o := newOptions(opt)
	id, showValue := o.id, o.showValue
	e := control("Slider", id, "slider")
	track := ui.NewElement("Box").Named(id + "/track").Class("track")
	fill := ui.NewElement("Box").Named(id + "/fill").Class("fill")
	thumb := ui.NewElement("Box").Named(id + "/thumb").Class("thumb")
	_ = track.Add(fill, thumb)
	_ = e.Add(track)
	frac := func() float64 {
		if max <= min {
			return 0
		}
		return float64(snapTo(get(), min, max, 0)-min) / float64(max-min)
	}
	fill.BindStyle(func(s *ui.Style) { s.Width(ui.Percent(frac() * 100)) })
	thumb.BindStyle(func(s *ui.Style) { s.Position(ui.PositionAbsolute).Left(ui.Percent(frac() * 100)) })
	var val *ui.Element
	if showValue {
		val = ui.Label("").Named(id + "/value")
		val.BindText(func() string { return fmt.Sprint(get()) })
		_ = e.Add(val)
	}
	e.OnUpdate(func(el *ui.Element) { el.SetValue(fmt.Sprint(get())) })
	e.SetValue(fmt.Sprint(get()))
	change := func(v T) {
		v = snapTo(v, min, max, step)
		if v != get() {
			set(v)
			e.SetValue(fmt.Sprint(v))
		}
	}
	e.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
		cur := get()
		switch ev.Key {
		case "ArrowRight":
			change(cur + step)
		case "ArrowLeft":
			change(cur - step)
		case "PageUp":
			change(cur + 10*step)
		case "PageDown":
			change(cur - 10*step)
		case "Home":
			change(min)
		case "End":
			change(max)
		default:
			return false
		}
		return true
	})
	pointer := func(ev *ui.Event) bool {
		b := track.AbsoluteBounds()
		if b.W <= 0 {
			return false
		}
		f := math.Max(0, math.Min(1, (ev.X-b.X)/b.W))
		change(min + T(f*float64(max-min)))
		return true
	}
	e.On(ui.PointerDown, func(_ *ui.Element, ev *ui.Event) bool {
		if t := e.Tree(); t != nil {
			t.CapturePointer(e)
		}
		return pointer(ev)
	})
	e.On(ui.PointerMove, func(_ *ui.Element, ev *ui.Event) bool { return e.IsPressed() && pointer(ev) })
	e.On(ui.PointerUp, func(*ui.Element, *ui.Event) bool {
		if t := e.Tree(); t != nil && t.PointerCaptor() == e {
			t.ReleasePointer()
		}
		return false
	})
	return e
}

// NumberStepper returns an integer field with minus and plus buttons
// ("<id>/minus", "<id>/plus"), role "spinbutton". The same keys as
// [Slider] apply; the value stays within [min, max].
//
// Options read: [ID].
func NumberStepper(get func() int, set func(int), min, max, step int, opt ...Option) *ui.Element {
	id := newOptions(opt).id
	e := control("Stepper", id, "spinbutton")
	change := func(v int) {
		v = max2(min, min2(max, v))
		if v != get() {
			set(v)
			e.SetValue(fmt.Sprint(v))
		}
	}
	minus := Button("-", func() { change(get() - step) }, ID(id+"/minus"))
	plus := Button("+", func() { change(get() + step) }, ID(id+"/plus"))
	minus.Focusable(false)
	plus.Focusable(false)
	val := ui.Label("").BindText(func() string { return fmt.Sprint(get()) })
	_ = e.Add(minus, val, plus)
	e.SetValue(fmt.Sprint(get()))
	e.OnUpdate(func(el *ui.Element) { el.SetValue(fmt.Sprint(get())) })
	e.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
		cur := get()
		switch ev.Key {
		case "ArrowRight":
			change(cur + step)
		case "ArrowLeft":
			change(cur - step)
		case "PageUp":
			change(cur + 10*step)
		case "PageDown":
			change(cur - 10*step)
		case "Home":
			change(min)
		case "End":
			change(max)
		default:
			return false
		}
		return true
	})
	return e
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max2(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Progress returns a progress bar showing get()/max as a fraction between
// 0 and 1 (kind "Progress", role "progressbar", value the fraction as text).
//
// Options read: [ID].
func Progress(get func() float64, max float64, opt ...Option) *ui.Element {
	id := newOptions(opt).id
	e := ui.NewElement("Progress").SetRole("progressbar")
	if id != "" {
		e.Named(id)
	}
	frac := func() float64 {
		if max <= 0 {
			return 0
		}
		return math.Max(0, math.Min(1, get()/max))
	}
	fill := ui.NewElement("Box").Class("fill")
	fill.BindStyle(func(s *ui.Style) { s.Width(ui.Percent(frac() * 100)) })
	_ = e.Add(fill)
	e.SetValue(fmt.Sprint(frac()))
	e.OnUpdate(func(el *ui.Element) { el.SetValue(fmt.Sprint(frac())) })
	return e
}

// Dropdown returns a single-choice dropdown: a head ("<id>/head") showing the
// chosen label (or the placeholder when no choice matches) and a popup
// ("<id>/popup") of options ("<id>/option/<i>") that is visible while open
// (the dropdown then has the class "open"). Clicking the head, or pressing
// Enter or Space on it, opens the popup and focuses the chosen option;
// focus stays inside while open; choosing an option or pressing Escape
// closes it and returns focus to the head.
//
// Options read: [ID] and [Placeholder].
func Dropdown[T comparable](choices []Choice[T], get func() T, set func(T), opt ...Option) *ui.Element {
	o := newOptions(opt)
	id, placeholder := o.id, o.placeholder
	d := ui.NewElement("Dropdown").SetRole("combobox")
	if id != "" {
		d.Named(id)
	}
	head := control("DropdownHead", id+"/head", "button")
	headLabel := ui.Label("")
	_ = head.Add(headLabel)
	popup := ui.NewElement("Popup").Named(id + "/popup").Class("popup").TrapFocus(true).SetVisible(false)
	popup.Column()
	_ = d.Add(head, popup)
	index := func() int {
		cur := get()
		for i, c := range choices {
			if c.Value == cur {
				return i
			}
		}
		return -1
	}
	label := func() string {
		if i := index(); i >= 0 {
			return choices[i].Label
		}
		return placeholder
	}
	var opts []*ui.Element
	open := false
	setOpen := func(on bool) {
		open = on
		d.SetClass("open", on)
		popup.SetVisible(on)
	}
	closeToHead := func() {
		setOpen(false)
		if t := d.Tree(); t != nil {
			t.Focus(head)
		}
	}
	for i, c := range choices {
		o := control("Option", fmt.Sprintf("%s/option/%d", id, i), "option")
		_ = o.Add(ui.Label(c.Label))
		o.SetValue(c.Label)
		o.OnClick(func() { set(c.Value); closeToHead() })
		opts = append(opts, o)
		_ = popup.Add(o)
	}
	head.OnClick(func() {
		if open {
			closeToHead()
			return
		}
		setOpen(true)
		target := head
		if i := index(); i >= 0 {
			target = opts[i]
		} else if len(opts) > 0 {
			target = opts[0]
		}
		if t := d.Tree(); t != nil {
			t.Focus(target)
		}
	})
	d.OnCancel(func() {
		if open {
			closeToHead()
		}
	})
	d.OnUpdate(func(el *ui.Element) {
		l := label()
		headLabel.SetText(l)
		el.SetValue(l)
		for i, o := range opts {
			o.SetClass("selected", i == index())
		}
	})
	headLabel.SetText(label())
	d.SetValue(label())
	return d
}

// TabPage is one page of [Tabs]: the tab's title, the page content and an
// optional id for the tab element ("<id>/tab/<i>" when empty).
type TabPage struct {
	Title   string
	Content *ui.Element
	ID      string
}

// Tabs returns a tab strip ("<id>/list", role "tablist") over page panels
// ("<id>/panel/<i>", role "tabpanel"); only the selected panel is visible and
// only the selected tab takes Tab focus. Left and Right on a tab, and
// Ctrl+PageDown and Ctrl+PageUp from anywhere inside, change the selection.
//
// Options read: [ID].
func Tabs(pages []TabPage, get func() int, set func(int), opt ...Option) *ui.Element {
	id := newOptions(opt).id
	root := ui.NewElement("Tabs").Column()
	if id != "" {
		root.Named(id)
	}
	list := ui.NewElement("TabList").Named(id + "/list").SetRole("tablist").Row()
	_ = root.Add(list)
	var tabs, panels []*ui.Element
	for i, p := range pages {
		tid := p.ID
		if tid == "" {
			tid = fmt.Sprintf("%s/tab/%d", id, i)
		}
		tab := control("Tab", tid, "tab")
		_ = tab.Add(ui.Label(p.Title))
		tab.SetValue(p.Title)
		tab.OnClick(func() { set(i) })
		tab.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
			j := i
			switch ev.Key {
			case "ArrowRight":
				j++
			case "ArrowLeft":
				j--
			default:
				return false
			}
			if j < 0 || j >= len(tabs) {
				return false
			}
			set(j)
			tabs[j].Focusable(true)
			if t := root.Tree(); t != nil {
				t.Focus(tabs[j])
			}
			return true
		})
		tabs = append(tabs, tab)
		_ = list.Add(tab)
		panel := ui.NewElement("TabPanel").Named(fmt.Sprintf("%s/panel/%d", id, i)).SetRole("tabpanel")
		if p.Content != nil {
			_ = panel.Add(p.Content)
		}
		panels = append(panels, panel)
		_ = root.Add(panel)
	}
	root.OnUpdate(func(*ui.Element) {
		sel := get()
		for i := range tabs {
			tabs[i].SetClass("selected", i == sel)
			tabs[i].Focusable(i == sel)
		}
		// Focus inside a page that is being hidden moves to the selected tab,
		// so the Ctrl+PageUp/PageDown keys keep a target.
		t := root.Tree()
		for i := range panels {
			if i != sel && panels[i].IsVisible() && t != nil && t.Focused() != nil && panels[i].Contains(t.Focused()) && sel >= 0 && sel < len(tabs) {
				t.Focus(tabs[sel])
			}
			panels[i].SetVisible(i == sel)
		}
	})
	root.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
		if ev.Mods&ui.ModCtrl == 0 {
			return false
		}
		j := get()
		switch ev.Key {
		case "PageDown":
			j++
		case "PageUp":
			j--
		default:
			return false
		}
		if j >= 0 && j < len(pages) {
			set(j)
		}
		return true
	})
	return root
}

// Card returns a titled panel holding the children (kind "Card").
func Card(title string, children ...*ui.Element) *ui.Element {
	c := ui.NewElement("Card").Column()
	if title != "" {
		_ = c.Add(ui.Label(title).Class("title"))
	}
	_ = c.Add(children...)
	return c
}

// Frame returns a container drawn with a nine-slice art asset behind its
// children (kind "Frame").
func Frame(art string, slice float64, children ...*ui.Element) *ui.Element {
	f := ui.NewElement("Frame").Column()
	f.Style(func(s *ui.Style) { s.BackgroundImage(art).BackgroundSlice(ui.Px(slice)) })
	_ = f.Add(children...)
	return f
}

// ScrollView returns a scroll container around content (kind "ScrollView",
// role "scrollview") with the parts "<id>/scroller", "<id>/vbar",
// "<id>/vthumb" and, when horizontal, "<id>/hbar" and "<id>/hthumb". The
// mouse wheel scrolls it; the thumbs follow the scroll position.
type ScrollView struct {
	root, scroller, content *ui.Element
}

// NewScrollView builds a [ScrollView].
//
// Options read: [ID] and [Horizontal].
func NewScrollView(content *ui.Element, opt ...Option) *ScrollView {
	o := newOptions(opt)
	id, horizontal := o.id, o.horizontal
	root := ui.NewElement("ScrollView").SetRole("scrollview").Row()
	if id != "" {
		root.Named(id)
	}
	sc := ui.NewElement("Scroller").Named(id + "/scroller").Grow(1)
	sc.Style(func(s *ui.Style) {
		if horizontal {
			s.Overflow(ui.OverflowScroll, ui.OverflowScroll)
		} else {
			s.Overflow(ui.OverflowHidden, ui.OverflowScroll)
		}
		s.Direction(ui.DirectionColumn).AlignItems(ui.AlignStart)
	})
	_ = sc.Add(content)
	content.Shrink(0)
	bar := func(name string, vertical bool) {
		b := ui.NewElement("ScrollBar").Named(id + "/" + name + "bar").Class("bar")
		th := ui.NewElement("ScrollThumb").Named(id + "/" + name + "thumb").Class("thumb")
		b.Style(func(s *ui.Style) {
			if vertical {
				s.Width(ui.Px(8))
			} else {
				s.Height(ui.Px(8))
			}
		})
		th.BindStyle(func(s *ui.Style) {
			sz, mx, pos := sc.ScrollSize(), sc.MaxScroll(), sc.Scroll()
			total, maxs, p := sz.X, mx.X, pos.X
			if vertical {
				total, maxs, p = sz.Y, mx.Y, pos.Y
			}
			frac, off := 1.0, 0.0
			if total > 0 {
				frac = (total - maxs) / total
			}
			if maxs > 0 {
				off = p / maxs * (1 - frac)
			}
			s.Position(ui.PositionAbsolute)
			if vertical {
				s.Width(ui.Percent(100)).Height(ui.Percent(frac * 100)).Top(ui.Percent(off * 100))
			} else {
				s.Height(ui.Percent(100)).Width(ui.Percent(frac * 100)).Left(ui.Percent(off * 100))
			}
		})
		_ = b.Add(th)
		_ = root.Add(b)
	}
	_ = root.Add(sc)
	bar("v", true)
	if horizontal {
		bar("h", false)
	}
	return &ScrollView{root: root, scroller: sc, content: content}
}

// Element returns the view's root element.
func (v *ScrollView) Element() *ui.Element { return v.root }

// Content returns the scrolled element.
func (v *ScrollView) Content() *ui.Element { return v.content }

// Scroller returns the scroll container holding the content.
func (v *ScrollView) Scroller() *ui.Element { return v.scroller }

package dom

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/changeset"
)

// builder writes change sets by hand, one set per call to flush.
type builder struct {
	t   testing.TB
	d   *Document
	seq uint64
	id  changeset.NodeID
	buf []changeset.Change
}

func newBuilder(t testing.TB) *builder { return &builder{t: t, d: New(), id: 1} }

func (b *builder) flush() {
	b.t.Helper()
	if len(b.buf) == 0 {
		return
	}
	b.seq++
	err := b.d.Apply(changeset.ChangeSet{Version: 3, Sequence: b.seq, Changes: b.buf})
	b.buf = nil
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *builder) el(parent changeset.NodeID, tag string, attrs ...string) changeset.NodeID {
	b.id++
	id := b.id
	b.buf = append(b.buf, changeset.Change{Kind: changeset.CreateElement, Node: id, Name: tag})
	for i := 0; i+1 < len(attrs); i += 2 {
		b.buf = append(b.buf, changeset.Change{Kind: changeset.SetAttribute, Node: id, Name: attrs[i], Value: attrs[i+1]})
	}
	b.buf = append(b.buf, changeset.Change{Kind: changeset.Insert, Node: parent, Other: id})
	return id
}

func (b *builder) text(parent changeset.NodeID, s string) changeset.NodeID {
	b.id++
	id := b.id
	b.buf = append(b.buf, changeset.Change{Kind: changeset.CreateText, Node: id, Value: s},
		changeset.Change{Kind: changeset.Insert, Node: parent, Other: id})
	return id
}

func (b *builder) listen(n changeset.NodeID, typ string) {
	b.buf = append(b.buf, changeset.Change{Kind: changeset.AddListener, Node: n, Name: typ})
}

func (b *builder) set(n changeset.NodeID, k changeset.Kind, name, value string) {
	b.buf = append(b.buf, changeset.Change{Kind: k, Node: n, Name: name, Value: value})
}

// recorder is a Dispatcher that notes events.
type recorder struct {
	log  []string
	each func(changeset.NodeID, *changeset.Event)
}

func (r *recorder) Dispatch(n changeset.NodeID, ev *changeset.Event) {
	r.log = append(r.log, ev.Type+"@"+string(rune('0'+n)))
	if r.each != nil {
		r.each(n, ev)
	}
}

func TestApplyProtocolViolations(t *testing.T) {
	apply := func(d *Document, seq uint64, cs ...changeset.Change) error {
		return d.Apply(changeset.ChangeSet{Version: 3, Sequence: seq, Changes: cs})
	}
	base := func() *Document {
		d := New()
		if err := apply(d, 1,
			changeset.Change{Kind: changeset.CreateElement, Node: 2, Name: "div"},
			changeset.Change{Kind: changeset.CreateText, Node: 3, Value: "t"},
			changeset.Change{Kind: changeset.CreateElement, Node: 4, Name: "p"},
			changeset.Change{Kind: changeset.Insert, Node: 1, Other: 2},
			changeset.Change{Kind: changeset.Insert, Node: 2, Other: 3},
		); err != nil {
			t.Fatal(err)
		}
		return d
	}
	cases := map[string][]changeset.Change{
		"unknown node":      {{Kind: changeset.SetAttribute, Node: 99, Name: "a", Value: "b"}},
		"reused id":         {{Kind: changeset.CreateElement, Node: 4, Name: "p"}},
		"id goes backwards": {{Kind: changeset.CreateElement, Node: 3, Name: "p"}},
		"insert in tree":    {{Kind: changeset.Insert, Node: 1, Other: 2}},
		"move detached":     {{Kind: changeset.Move, Node: 1, Other: 4}},
		"cycle":             {{Kind: changeset.Insert, Node: 4, Other: 4}},
		"text parent":       {{Kind: changeset.Insert, Node: 3, Other: 4}},
		"before not child":  {{Kind: changeset.Insert, Node: 2, Other: 4, Before: 1}},
		"set text on el":    {{Kind: changeset.SetText, Node: 2, Value: "x"}},
		"upper tag":         {{Kind: changeset.CreateElement, Node: 10, Name: "DIV"}},
		"empty tag":         {{Kind: changeset.CreateElement, Node: 10}},
		"bad namespace":     {{Kind: changeset.CreateElementNS, Node: 10, Name: "x", Value: "urn:x"}},
		"remove root":       {{Kind: changeset.Remove, Node: 1}},
		"move root":         {{Kind: changeset.Insert, Node: 2, Other: 1}},
	}
	for name, cs := range cases {
		d := base()
		err := apply(d, 2, cs...)
		var ce *changeset.Error
		if !errors.Is(err, changeset.ErrChangeSet) || !errors.As(err, &ce) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	d := base()
	for name, tc := range map[string]struct {
		v   int
		seq uint64
	}{"version 0": {0, 2}, "version 5": {5, 2}, "sequence repeats": {3, 1}, "sequence skips": {3, 3}} {
		if err := d.Apply(changeset.ChangeSet{Version: tc.v, Sequence: tc.seq, Changes: []changeset.Change{{Kind: changeset.Focus, Node: 2}}}); !errors.Is(err, changeset.ErrChangeSet) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// v3 kinds are refused in a version 2 set.
	if err := d.Apply(changeset.ChangeSet{Version: 2, Sequence: 2, Changes: []changeset.Change{{Kind: changeset.ScrollBy, Node: 2}}}); !errors.Is(err, changeset.ErrChangeSet) {
		t.Errorf("version 2 scroll: %v", err)
	}
}

func TestHTMLCanonicalForm(t *testing.T) {
	b := newBuilder(t)
	div := b.el(1, "div", "title", `a"b<&`, "data-z", "1", "data-a", "2")
	b.set(div, changeset.SetAttribute, "class", "x  y")
	b.set(div, changeset.SetStyle, "color", "red")
	b.set(div, changeset.SetStyle, "--a", "1")
	b.set(div, changeset.SetProperty, "value", "v&")
	b.text(div, "1 < 2 & 3 > 2")
	b.el(div, "br")
	in := b.el(div, "input", "type", "text")
	_ = in
	b.flush()
	want := `<div class="x y" data-a="2" data-z="1" title="a&quot;b&lt;&amp;" style="--a: 1; color: red" .value="v&amp;">` +
		`1 &lt; 2 &amp; 3 &gt; 2<br><input type="text"></div>`
	if got := b.d.HTML(); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := b.d.IndentedHTML(); !strings.Contains(got, "\n  <br>\n") {
		t.Fatalf("indented: %q", got)
	}
}

func TestMoveBeforeAndRemove(t *testing.T) {
	b := newBuilder(t)
	ul := b.el(1, "ul")
	a := b.el(ul, "li", "id", "a")
	bb := b.el(ul, "li", "id", "b")
	c := b.el(ul, "li", "id", "c")
	b.flush()
	b.buf = append(b.buf, changeset.Change{Kind: changeset.Move, Node: ul, Other: c, Before: a})
	b.flush()
	if got := b.d.HTML(); got != `<ul><li id="c"></li><li id="a"></li><li id="b"></li></ul>` {
		t.Fatal(got)
	}
	b.buf = append(b.buf, changeset.Change{Kind: changeset.Remove, Node: ul})
	b.flush()
	if b.d.Len() != 1 || b.d.Node(bb) != nil {
		t.Fatalf("%d nodes left", b.d.Len())
	}
}

func TestSelectors(t *testing.T) {
	b := newBuilder(t)
	root := b.el(1, "div", "id", "r", "class", "a b")
	for _, n := range []string{"one", "two", "three", "four"} {
		li := b.el(root, "li", "class", n, "lang", "en-US", "data-v", "Hello World")
		b.text(li, n)
	}
	b.el(root, "p")
	b.el(root, "span")
	svg := b.id + 1
	b.buf = append(b.buf, changeset.Change{Kind: changeset.CreateElementNS, Node: svg, Name: "linearGradient", Value: changeset.SVGNamespace},
		changeset.Change{Kind: changeset.Insert, Node: root, Other: svg})
	b.id = svg
	b.flush()
	count := func(sel string) int {
		t.Helper()
		ns, err := b.d.QueryAll(sel)
		if err != nil {
			t.Fatalf("%q: %v", sel, err)
		}
		return len(ns)
	}
	for sel, want := range map[string]int{
		"li":                                4,
		"LI":                                4,
		"lineargradient":                    0,
		"linearGradient":                    1,
		"li:nth-child(2n)":                  2,
		"li:nth-last-child(1)":              0, // the last children are p, span and the gradient
		"li:nth-of-type(odd)":               2,
		"li:nth-last-of-type(1)":            1,
		"li:first-of-type, li:last-of-type": 2,
		"p:only-of-type":                    1,
		"p:only-child":                      0,
		"li:not(.one, .two)":                2,
		":is(.one, .two)":                   2,
		":where(p, span)":                   2,
		"#r > li ~ p":                       1,
		"li + p":                            1,
		"li + li + li + li + p":             1,
		"[data-v='hello world' i]":          4,
		"[data-v='hello world']":            0,
		"[data-v^=Hello]":                   4,
		`[lang|="en"]`:                      4,
		"li.one.two":                        0,
		"div.a.b#r":                         1,
		`li\.x`:                             0,
		"li:empty":                          0,
		"p:empty":                           1,
	} {
		if got := count(sel); got != want {
			t.Errorf("%q matched %d, want %d", sel, got, want)
		}
	}
}

// Selectors 4 section 6.1: `[n=1]` is invalid, `[n=one]` and `[n='1']` are not.
// CSS Syntax 3 section 5.4.8: a block open at the end of the input is closed
// there. Selectors 4 section 3.6: a pseudo-element is valid and matches nothing.
func TestSelectorsFollowTheSpecs(t *testing.T) {
	b := newBuilder(t)
	root := b.el(1, "ul", "id", "r")
	b.el(root, "li", "n", "1")
	b.el(root, "li", "n", "one")
	b.el(root, "li")
	b.flush()
	for sel, want := range map[string]int{
		"[n]":            2,
		"[n":             2,
		"li[n":           2,
		"[n=one]":        1,
		"[n='1']":        1,
		"[n='1":          1,
		"[n=one i":       1,
		"li::before":     0,
		"li::AFTER":      0,
		"li::marker, ul": 1,
	} {
		ns, err := b.d.QueryAll(sel)
		if err != nil {
			t.Errorf("%q: %v", sel, err)
		} else if len(ns) != want {
			t.Errorf("%q matched %d, want %d", sel, len(ns), want)
		}
	}
	if _, err := b.d.QueryAll("[n=1]"); !errors.Is(err, ErrSelector) {
		t.Errorf("[n=1]: err = %v, want ErrSelector", err)
	}
}

func TestSelectorErrors(t *testing.T) {
	d := New()
	for _, sel := range []string{"", "  ", ">", "a >", "a,", ",a", "[", "[a=]", "[=a]", "[a!=b]", "[n=1]", "[n=-]", "a:nope", "a::nope", "a::before::after", "a::before.x", ":not(::before)", ":is(a::before)", ":nth-child(x)", ":nth-child()", ":not()", ":not(", "a b)", "1a",
		":nth-child(2n+)", ":nth-child(+ 2)", "a{", "[a=b c]", "a:is(", ":not(:not(:not(" + strings.Repeat("a", 3) + ")))))"} {
		_, err := d.QueryAll(sel)
		var se *SelectorError
		if !errors.Is(err, ErrSelector) || !errors.As(err, &se) {
			t.Errorf("%q: err = %v", sel, err)
		}
	}
	deep := strings.Repeat(":not(", 5000) + "a" + strings.Repeat(")", 5000)
	if _, err := Compile(deep); !errors.Is(err, ErrSelector) {
		t.Errorf("deep nesting: %v", err)
	}
	if _, err := Compile(strings.Repeat("a ", 100)); !errors.Is(err, ErrSelector) {
		t.Errorf("100 compounds: %v", err)
	}
	if _, err := Compile(strings.Repeat("a", maxSelectorLen+1)); !errors.Is(err, ErrSelector) {
		t.Errorf("long selector: %v", err)
	}
}

// Backtracking through combinators stays polynomial.
func TestSelectorWorstCase(t *testing.T) {
	b := newBuilder(t)
	parent := changeset.NodeID(1)
	for i := 0; i < 60; i++ {
		parent = b.el(parent, "a")
	}
	b.el(parent, "c")
	b.flush()
	sel := strings.Repeat("a ", 30) + "b c"
	ns, err := b.d.QueryAll(sel)
	if err != nil || len(ns) != 0 {
		t.Fatalf("%v %d", err, len(ns))
	}
}

func TestFocusAndTabOrder(t *testing.T) {
	b := newBuilder(t)
	b.el(1, "input", "id", "a")
	b.el(1, "button", "id", "b", "tabindex", "2")
	b.el(1, "div", "id", "c", "tabindex", "-1")
	b.el(1, "a", "id", "d", "href", "#")
	b.el(1, "a", "id", "nohref")
	b.el(1, "input", "id", "off", "disabled", "")
	b.el(1, "input", "id", "hid", "type", "hidden")
	hid := b.el(1, "div", "hidden", "")
	b.el(hid, "button", "id", "inhidden")
	b.el(1, "div", "id", "e", "tabindex", "0", "inert", "")
	b.el(1, "button", "id", "g", "style", "")
	b.set(b.id, changeset.SetStyle, "display", "none")
	fs := b.el(1, "fieldset", "disabled", "")
	b.el(fs, "input", "id", "infs")
	b.flush()
	ids := func() []string {
		var out []string
		for _, id := range b.d.TabbableNodes(changeset.Root) {
			v, _ := b.d.Node(id).Attr("id")
			out = append(out, v)
		}
		return out
	}
	want := []string{"b", "a", "d"}
	if got := ids(); !reflect.DeepEqual(got, want) {
		t.Fatalf("tab order %v, want %v", got, want)
	}
	// Tab walks it and wraps; Shift+Tab goes back.
	var seq []string
	for i := 0; i < 4; i++ {
		b.d.Press("Tab", 0)
		v, _ := b.d.Active().Attr("id")
		seq = append(seq, v)
	}
	if !reflect.DeepEqual(seq, []string{"b", "a", "d", "b"}) {
		t.Fatalf("Tab: %v", seq)
	}
	b.d.Press("Tab", changeset.ModShift)
	if v, _ := b.d.Active().Attr("id"); v != "d" {
		t.Fatalf("Shift+Tab wrapped to %q", v)
	}
	// tabindex=-1 is focusable but not tabbable; a disabled one is neither.
	if err := b.d.Focus("#c"); err != nil || b.d.Active() == nil {
		t.Fatal("tabindex=-1 not focusable")
	}
	if v, _ := b.d.Active().Attr("id"); v != "c" {
		t.Fatalf("active %q", v)
	}
	_ = b.d.Focus("#off")
	if v, _ := b.d.Active().Attr("id"); v != "c" {
		t.Fatal("a disabled input took focus")
	}
	if err := b.d.Focus("#nothing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestFocusEventsOrderAndBubbling(t *testing.T) {
	b := newBuilder(t)
	box := b.el(1, "div", "id", "box")
	x := b.el(box, "input", "id", "x")
	y := b.el(box, "input", "id", "y")
	for _, n := range []changeset.NodeID{box, x, y} {
		for _, typ := range []string{"focus", "blur", "focusin", "focusout"} {
			b.listen(n, typ)
		}
	}
	b.flush()
	rec := &recorder{}
	b.d.SetDispatcher(rec)
	_ = b.d.Focus("#x")
	_ = b.d.Focus("#y")
	_ = b.d.Blur("#y")
	// focus and blur do not bubble to the box; focusin and focusout do.
	n := func(id changeset.NodeID) string { return string(rune('0' + id)) }
	want := []string{
		"focus@" + n(x), "focusin@" + n(x), "focusin@" + n(box),
		"blur@" + n(x), "focusout@" + n(x), "focusout@" + n(box),
		"focus@" + n(y), "focusin@" + n(y), "focusin@" + n(box),
		"blur@" + n(y), "focusout@" + n(y), "focusout@" + n(box),
	}
	if !reflect.DeepEqual(rec.log, want) {
		t.Fatalf("events\n got %v\nwant %v", rec.log, want)
	}
}

func TestStopPropagationAndFocusRequest(t *testing.T) {
	b := newBuilder(t)
	box := b.el(1, "div")
	btn := b.el(box, "button", "id", "b")
	b.listen(box, "click")
	b.listen(btn, "click")
	b.flush()
	rec := &recorder{each: func(n changeset.NodeID, ev *changeset.Event) { ev.StopPropagation() }}
	b.d.SetDispatcher(rec)
	if err := b.d.Click("#b"); err != nil {
		t.Fatal(err)
	}
	if len(rec.log) != 1 {
		t.Fatalf("stopPropagation let the event through: %v", rec.log)
	}
	// A Focus change takes effect after the whole set, so a node created in the same set can be focused.
	b2 := newBuilder(t)
	b2.el(1, "input", "id", "n")
	b2.buf = append(b2.buf, changeset.Change{Kind: changeset.Focus, Node: b2.id})
	b2.flush()
	if b2.d.ActiveElement() != b2.id {
		t.Fatal("Focus in the creating set did not focus")
	}
	// Removing the focused element leaves nothing focused and raises nothing.
	b2.buf = append(b2.buf, changeset.Change{Kind: changeset.Remove, Node: b2.id})
	b2.flush()
	if b2.d.ActiveElement() != 0 {
		t.Fatal("removed element still active")
	}
}

func TestClickDefaultActions(t *testing.T) {
	b := newBuilder(t)
	cb := b.el(1, "input", "id", "cb", "type", "checkbox")
	r1 := b.el(1, "input", "id", "r1", "type", "radio", "name", "g")
	b.el(1, "input", "id", "r2", "type", "radio", "name", "g", "checked", "")
	lab := b.el(1, "label", "for", "cb")
	b.text(lab, "toggle")
	dis := b.el(1, "input", "id", "dis", "type", "checkbox", "disabled", "")
	b.listen(cb, "click")
	b.listen(cb, "change")
	b.listen(dis, "click")
	b.flush()
	_, _ = r1, dis
	rec := &recorder{}
	b.d.SetDispatcher(rec)
	checked := func(sel string) string {
		n, _ := b.d.Query(sel)
		v, _ := n.Property("checked")
		return v
	}
	_ = b.d.Click("#cb")
	if checked("#cb") != "true" {
		t.Fatal("checkbox did not toggle")
	}
	_ = b.d.Click("label")
	if checked("#cb") != "false" || b.d.Active().ID() != cb {
		t.Fatal("label click did not toggle and focus its control")
	}
	if got := strings.Join(rec.log, " "); !strings.Contains(got, "click@") || !strings.Contains(got, "change@") {
		t.Fatalf("events: %v", rec.log)
	}
	_ = b.d.Click("#r1")
	if checked("#r1") != "true" || checked("#r2") != "false" {
		t.Fatalf("radio group: r1=%s r2=%s", checked("#r1"), checked("#r2"))
	}
	rec.log = nil
	_ = b.d.Click("#dis")
	if len(rec.log) != 0 || checked("#dis") != "" {
		t.Fatalf("disabled control reacted: %v", rec.log)
	}
	// PreventDefault in a click listener stops the toggle.
	rec.each = func(n changeset.NodeID, ev *changeset.Event) { ev.PreventDefault() }
	_ = b.d.Click("#cb")
	if checked("#cb") != "false" {
		t.Fatal("prevented click toggled")
	}
}

func TestPressActivation(t *testing.T) {
	b := newBuilder(t)
	btn := b.el(1, "button", "id", "b")
	a := b.el(1, "a", "id", "a", "href", "#")
	d := b.el(1, "div", "id", "d", "tabindex", "0")
	for _, n := range []changeset.NodeID{btn, a, d} {
		b.listen(n, "click")
	}
	b.listen(btn, "keydown")
	b.flush()
	clicks := 0
	rec := &recorder{each: func(n changeset.NodeID, ev *changeset.Event) {
		if ev.Type == "click" {
			clicks++
		}
	}}
	b.d.SetDispatcher(rec)
	_ = b.d.Focus("#b")
	b.d.Press("Enter", 0)
	b.d.Press(" ", 0)
	b.d.Press("x", 0)
	if clicks != 2 {
		t.Fatalf("button: %d clicks", clicks)
	}
	_ = b.d.Focus("#d")
	b.d.Press("Enter", 0)
	b.d.Press(" ", 0)
	if clicks != 2 {
		t.Fatal("a div activated")
	}
	_ = b.d.Focus("#a")
	b.d.Press("Enter", 0)
	b.d.Press(" ", 0)
	if clicks != 3 {
		t.Fatalf("link: Enter only, got %d", clicks)
	}
	// A prevented keydown stops both activations.
	rec.each = func(n changeset.NodeID, ev *changeset.Event) {
		if ev.Type == "keydown" {
			ev.PreventDefault()
		}
		if ev.Type == "click" {
			clicks++
		}
	}
	_ = b.d.Focus("#b")
	b.d.Press("Enter", 0)
	b.d.Press(" ", 0)
	if clicks != 3 {
		t.Fatalf("prevented keydown still clicked: %d", clicks)
	}
}

func TestInputSetsValueAndRaisesEvents(t *testing.T) {
	b := newBuilder(t)
	in := b.el(1, "input", "id", "i")
	b.listen(in, "input")
	b.listen(in, "change")
	b.flush()
	var got []string
	b.d.SetDispatcher(&recorder{each: func(n changeset.NodeID, ev *changeset.Event) { got = append(got, ev.Type+"="+ev.Value) }})
	if err := b.d.Input("#i", "ab", false); err != nil {
		t.Fatal(err)
	}
	_ = b.d.Input("#i", "abc", true)
	if !reflect.DeepEqual(got, []string{"input=ab", "input=abc", "change=abc"}) {
		t.Fatal(got)
	}
	if b.d.HTML() != `<input id="i" .value="abc">` {
		t.Fatal(b.d.HTML())
	}
}

func TestQueriesAndBoxes(t *testing.T) {
	b := newBuilder(t)
	box := b.el(1, "div", "id", "box")
	hidden := b.el(1, "div", "id", "h")
	b.set(hidden, changeset.SetStyle, "display", "none")
	b.flush()
	if _, ok := b.d.BoundingClientRect(box); ok {
		t.Fatal("a box nobody set")
	}
	if err := b.d.SetBox("#box", changeset.Rect{X: 1, Y: 2, W: 3, H: 4}); err != nil {
		t.Fatal(err)
	}
	r, ok := b.d.BoundingClientRect(box)
	if !ok || r.Right() != 4 || r.Bottom() != 6 {
		t.Fatalf("%+v %v", r, ok)
	}
	b.d.SetBoxResolver(func(n *Node) (changeset.Rect, bool) { return changeset.Rect{W: 9}, true })
	if r, ok := b.d.BoundingClientRect(hidden); ok {
		t.Fatalf("display:none has a box %+v", r)
	}
	if err := b.d.SetBox("#nope", changeset.Rect{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if b.d.Contains(box, hidden) || !b.d.Contains(box, box) || !b.d.Contains(changeset.Root, hidden) {
		t.Fatal("contains")
	}
	if _, ok := b.d.BoundingClientRect(9999); ok {
		t.Fatal("unknown node has a box")
	}
}

func TestScrollRequests(t *testing.T) {
	b := newBuilder(t)
	sc := b.el(1, "div", "id", "sc")
	b.set(sc, changeset.SetStyle, "overflow", "auto")
	item := b.el(sc, "div", "id", "item")
	plain := b.el(1, "div", "id", "plain")
	b.flush()
	_ = b.d.SetScrollMetrics("#sc", changeset.ScrollMetrics{ScrollWidth: 300, ScrollHeight: 900, ClientWidth: 100, ClientHeight: 100})
	_ = b.d.SetScrollMetrics("#plain", changeset.ScrollMetrics{ScrollWidth: 300, ScrollHeight: 900, ClientWidth: 100, ClientHeight: 100})
	_ = b.d.SetBox("#sc", changeset.Rect{X: 0, Y: 0, W: 100, H: 100})
	_ = b.d.SetBox("#item", changeset.Rect{X: 0, Y: 500, W: 50, H: 20})
	b.buf = append(b.buf,
		changeset.Change{Kind: changeset.ScrollTo, Node: sc, Name: "50", Value: "5000"},
		changeset.Change{Kind: changeset.ScrollTo, Node: plain, Name: "50", Value: "50"},
	)
	b.flush()
	m, _ := b.d.ScrollMetrics(sc)
	if m.ScrollLeft != 50 || m.ScrollTop != 800 { // clamped to scrollHeight - clientHeight
		t.Fatalf("ScrollTo: %+v", m)
	}
	if got, _ := b.d.ScrollMetrics(plain); got.ScrollLeft != 0 || got.ScrollTop != 0 {
		t.Fatal("an element that is not a scroll container scrolled")
	}
	b.buf = append(b.buf, changeset.Change{Kind: changeset.ScrollBy, Node: sc, Name: "-10", Value: "-1000"})
	b.flush()
	if m, _ = b.d.ScrollMetrics(sc); m.ScrollLeft != 40 || m.ScrollTop != 0 {
		t.Fatalf("ScrollBy: %+v", m)
	}
	b.buf = append(b.buf, changeset.Change{Kind: changeset.ScrollIntoView, Node: item, Name: "start", Value: "nearest"})
	b.flush()
	if m, _ = b.d.ScrollMetrics(sc); m.ScrollTop != 500 {
		t.Fatalf("ScrollIntoView start: %+v", m)
	}
	// Garbage numbers count as 0 (CSSOM View's normalisation); nothing panics.
	b.buf = append(b.buf, changeset.Change{Kind: changeset.ScrollTo, Node: sc, Name: "NaN", Value: "1e999"})
	b.flush()
}

func TestReplayBringsASecondDocumentUpToDate(t *testing.T) {
	b := newBuilder(t)
	p := b.el(1, "p", "class", "a")
	b.text(p, "hi")
	b.flush()
	b.set(p, changeset.AddClass, "b", "")
	b.flush()
	other := New()
	if err := other.Replay(b.d.Commits()); err != nil {
		t.Fatal(err)
	}
	if other.HTML() != b.d.HTML() {
		t.Fatalf("%s != %s", other.HTML(), b.d.HTML())
	}
	// Starting mid-stream fails with a protocol error.
	if err := New().Replay(b.d.Commits()[1:]); !errors.Is(err, changeset.ErrChangeSet) {
		t.Fatalf("mid-stream replay: %v", err)
	}
}

func TestCommitsAreBounded(t *testing.T) {
	b := newBuilder(t)
	b.d = New(WithMaxCommits(3))
	p := b.el(1, "p")
	b.flush()
	for i := 0; i < 10; i++ {
		b.set(p, changeset.SetAttribute, "n", "x")
		b.flush()
	}
	if got := len(b.d.Commits()); got != 3 {
		t.Fatalf("%d commits kept", got)
	}
}

func TestDeepTreeRemoval(t *testing.T) {
	b := newBuilder(t)
	parent := changeset.NodeID(1)
	top := changeset.NodeID(0)
	for i := 0; i < 20000; i++ {
		parent = b.el(parent, "div")
		if top == 0 {
			top = parent
		}
	}
	b.flush()
	b.buf = append(b.buf, changeset.Change{Kind: changeset.Remove, Node: top})
	b.flush()
	if b.d.Len() != 1 {
		t.Fatalf("%d nodes", b.d.Len())
	}
}

func TestQueryNotFoundAndNodeActions(t *testing.T) {
	b := newBuilder(t)
	btn := b.el(1, "button")
	b.flush()
	if _, err := b.d.Query("a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no match: %v", err)
	}
	n, err := b.d.Query("button")
	if err != nil || n.ID() != btn {
		t.Fatalf("match: %v %v", n, err)
	}
	n.SetBox(changeset.Rect{W: 5, H: 6})
	if r, ok := b.d.BoundingClientRect(btn); !ok || r.W != 5 || r.H != 6 {
		t.Fatalf("box %v %v", r, ok)
	}
}

// A scroll request that moves an element's offsets raises a scroll event at it, once; one that
// leaves them where they were raises none (CSSOM View).
func TestScrollRequestsRaiseScrollEvents(t *testing.T) {
	b := newBuilder(t)
	sc := b.el(1, "div", "id", "sc")
	b.set(sc, changeset.SetStyle, "overflow", "auto")
	inner := b.el(sc, "div", "id", "inner")
	b.set(sc, changeset.AddListener, "scroll", "")
	b.flush()
	_ = b.d.SetScrollMetrics("#sc", changeset.ScrollMetrics{ScrollWidth: 100, ScrollHeight: 900, ClientWidth: 100, ClientHeight: 100})
	_ = b.d.SetBox("#sc", changeset.Rect{X: 0, Y: 0, W: 100, H: 100})
	_ = b.d.SetBox("#inner", changeset.Rect{X: 0, Y: 500, W: 50, H: 20})
	var got []string
	b.d.SetDispatcher(&recorder{each: func(n changeset.NodeID, ev *changeset.Event) {
		got = append(got, ev.Type+"@"+string(rune('0'+int(n))))
	}})
	scroll := func(c changeset.Change) []string {
		got = nil
		b.buf = append(b.buf, c)
		b.flush()
		return got
	}
	if g := scroll(changeset.Change{Kind: changeset.ScrollTo, Node: sc, Value: "40"}); len(g) != 1 || !strings.HasPrefix(g[0], "scroll@") {
		t.Fatalf("ScrollTo raised %v", g)
	}
	if g := scroll(changeset.Change{Kind: changeset.ScrollTo, Node: sc, Value: "40"}); len(g) != 0 {
		t.Fatalf("a scroll to the same place raised %v", g)
	}
	if g := scroll(changeset.Change{Kind: changeset.ScrollBy, Node: sc, Value: "10"}); len(g) != 1 {
		t.Fatalf("ScrollBy raised %v", g)
	}
	if g := scroll(changeset.Change{Kind: changeset.ScrollIntoView, Node: inner, Name: "start", Value: "nearest"}); len(g) != 1 {
		t.Fatalf("ScrollIntoView raised %v", g)
	}
}

package kit

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/ui"
)

func newHost(t testing.TB) (*ui.Tree, *Host, *ui.Element) {
	t.Helper()
	tr := ui.NewTree(ui.MonospaceMeasurer{})
	h := NewHost(tr, Theme(Light()))
	scr := ui.Column().Named("screen")
	h.AttachTo(scr)
	if err := tr.Root().Add(scr); err != nil {
		t.Fatal(err)
	}
	if err := tr.SetViewport(800, 600, 1); err != nil {
		t.Fatal(err)
	}
	return tr, h, scr
}

func typeText(h *Host, s string) { h.Dispatch(&ui.Event{Kind: ui.TextInput, Text: s}) }

func press(h *Host, key string, mods ui.KeyModifiers) bool {
	return h.Dispatch(&ui.Event{Kind: ui.KeyDown, Key: key, Mods: mods})
}

func field(t testing.TB, o TextInputOptions) (*Host, *TextInput) {
	t.Helper()
	tr, h, scr := newHost(t)
	o.ID = "ti"
	ti := NewTextInput(o)
	_ = scr.Add(ti.Element())
	tr.Update()
	if !tr.Focus(ti.Element()) {
		t.Fatal("field does not take focus")
	}
	return h, ti
}

func TestGraphemeBreaks(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"e\u0301", 1},
		{"a\r\nb", 3},
		{"\U0001F1E9\U0001F1EA\U0001F1EB\U0001F1F7", 2},   // two flags
		{"\U0001F468\u200D\U0001F469\u200D\U0001F467", 1}, // ZWJ family
		{"\U0001F44D\U0001F3FD", 1},                       // skin-tone modifier
		{"\u1112\u1161\u11AB", 1},                         // conjoining jamo
		{"\u0928\u093F", 1},                               // spacing mark
		{"a\u200Db", 2},                                   // ZWJ attaches to its left
		{strings.Repeat("\U0001F1E9", 3), 2},              // odd regional indicator
	}
	for _, c := range cases {
		if got := len(graphemeBreaks([]rune(c.in))) - 1; got != c.want {
			t.Errorf("%q: %d clusters, want %d", c.in, got, c.want)
		}
	}
}

func TestTextInputEditing(t *testing.T) {
	var got []string
	text := ""
	h, ti := field(t, TextInputOptions{Get: func() string { return text }, Set: func(s string) { text = s; got = append(got, s) }})
	typeText(h, "héllo")
	press(h, "ArrowLeft", ui.ModShift)
	press(h, "ArrowLeft", ui.ModShift)
	if ti.SelectedText() != "lo" {
		t.Fatalf("selection %q", ti.SelectedText())
	}
	typeText(h, "p")
	if text != "hélp" || ti.CaretIndex() != 4 {
		t.Fatalf("text %q caret %d", text, ti.CaretIndex())
	}
	press(h, "Backspace", 0)
	press(h, "Home", 0)
	press(h, "Delete", 0)
	if text != "él" {
		t.Fatalf("after delete %q", text)
	}
	// Setting an identical text is not a change.
	n := len(got)
	ti.SelectAll()
	typeText(h, "él")
	if len(got) != n {
		t.Errorf("Set called for an unchanged text: %v", got[n:])
	}
}

func TestTextInputClusters(t *testing.T) {
	h, ti := field(t, TextInputOptions{MaxLength: 3})
	typeText(h, "e\u0301\U0001F1E9\U0001F1EA\U0001F44D\U0001F3FD!")
	if ti.GraphemeCount() != 3 || ti.FieldText() != "e\u0301\U0001F1E9\U0001F1EA\U0001F44D\U0001F3FD" {
		t.Fatalf("max length counts clusters, got %q (%d)", ti.FieldText(), ti.GraphemeCount())
	}
	press(h, "Backspace", 0)
	if ti.GraphemeCount() != 2 {
		t.Errorf("Backspace removed part of a cluster: %q", ti.FieldText())
	}
	ti.Select(1, 1) // inside "e\u0301": snaps to a boundary
	if ti.SelectionStart() != 0 {
		t.Errorf("selection start %d, want 0", ti.SelectionStart())
	}
}

func TestTextInputClipboardPrecedence(t *testing.T) {
	own, tree, def := &MemoryClipboard{}, &MemoryClipboard{}, &MemoryClipboard{}

	tr, h, scr := newHost(t)
	h.SetClipboard(def)
	a := NewTextInput(TextInputOptions{ID: "a", Clipboard: own})
	b := NewTextInput(TextInputOptions{ID: "b"})
	_ = scr.Add(a.Element(), b.Element())
	tr.Update()
	for _, f := range []*TextInput{a, b} {
		tr.Focus(f.Element())
		typeText(h, "x")
		f.SelectAll()
		f.Copy()
	}
	if s, _ := own.Text(); s != "x" {
		t.Errorf("explicit clipboard %q", s)
	}
	if s, _ := def.Text(); s != "x" {
		t.Errorf("host clipboard %q", s)
	}
	h.SetTreeClipboard(tree)
	b.Copy()
	if s, ok := tree.Text(); !ok || s != "x" {
		t.Errorf("tree clipboard %q %v", s, ok)
	}
	h.SetTreeClipboard(nil)
}

func TestTextInputPasswordAndValidate(t *testing.T) {
	clip := &MemoryClipboard{}
	clip.SetText("keep")
	h, ti := field(t, TextInputOptions{Password: true, Clipboard: clip})
	typeText(h, "abc")
	ti.SelectAll()
	ti.Copy()
	ti.Cut()
	if s, _ := clip.Text(); s != "keep" || ti.FieldText() != "abc" {
		t.Errorf("password leaked or was cut: clip %q text %q", s, ti.FieldText())
	}
	if v := ti.Element().Value(); v != "" {
		t.Errorf("password value %q", v)
	}

	h, ti = field(t, TextInputOptions{Validate: func(s string) bool { return strings.Trim(s, "0123456789") == "" }})
	typeText(h, "12")
	typeText(h, "x")
	if ti.FieldText() != "12" {
		t.Errorf("validate let %q through", ti.FieldText())
	}
}

func TestTextInputComposition(t *testing.T) {
	h, ti := field(t, TextInputOptions{})
	h.Dispatch(&ui.Event{Kind: ui.Composition, Text: "ni", Start: 0, End: 2})
	if ti.Preedit() != "ni" || ti.FieldText() != "" {
		t.Fatalf("preedit %q text %q", ti.Preedit(), ti.FieldText())
	}
	typeText(h, "你")
	if ti.Preedit() != "" || ti.FieldText() != "你" {
		t.Errorf("commit: preedit %q text %q", ti.Preedit(), ti.FieldText())
	}
}

func TestTextInputCaretGeometry(t *testing.T) {
	h, ti := field(t, TextInputOptions{})
	typeText(h, "hello")
	if x := ti.CaretX(); x <= 0 {
		t.Errorf("CaretX %v", x)
	}
	r, ok := ti.Element().Tree().TextInputArea()
	if !ok || r.W != 1 || r.H <= 0 {
		t.Errorf("TextInputArea %v %v", r, ok)
	}
	press(h, "Home", 0)
	if ti.CaretX() != 0 {
		t.Errorf("CaretX at Home %v", ti.CaretX())
	}
}

func TestListFocusSelectsFirst(t *testing.T) {
	tr, h, scr := newHost(t)
	var sel []int
	l := TextList(func() []string { return []string{"a", "b", "c"} }, func(s string) string { return s },
		ListOptions[string]{RowHeight: ui.Px(20), OnSelect: func(_ string, i int) { sel = append(sel, i) }, ID: "ls"})
	_ = scr.Add(l.Element())
	tr.Update()
	tr.Focus(l.Element())
	press(h, "ArrowDown", 0)
	if len(sel) != 2 || sel[0] != 0 || sel[1] != 1 {
		t.Errorf("selections %v", sel)
	}
	if err := l.Select(3); err == nil {
		t.Error("Select out of range succeeded")
	}
}

func TestTabsFocusLeavesHiddenPage(t *testing.T) {
	tr, h, scr := newHost(t)
	sel := 0
	inp := Button("in page", func() {}, ID("inp"))
	_ = scr.Add(Tabs([]TabPage{{Title: "One", Content: inp}, {Title: "Two", Content: ui.Label("b")}}, func() int { return sel }, func(i int) { sel = i }, ID("t")))
	tr.Update()
	tr.Focus(inp)
	press(h, "PageDown", ui.ModCtrl)
	if sel != 1 {
		t.Fatalf("page %d", sel)
	}
	if !press(h, "PageUp", ui.ModCtrl) || sel != 0 {
		t.Errorf("Ctrl+PageUp from the hidden page: page %d", sel)
	}
}

func TestThemeLintsClean(t *testing.T) {
	for name, tk := range map[string]Tokens{"light": Light(), "dark": Dark()} {
		if r := Lint(tk); !r.Passed {
			t.Errorf("%s theme fails its own lint: %+v", name, r.Failures)
		}
	}
}

func BenchmarkTextInputType(b *testing.B) {
	h, ti := field(b, TextInputOptions{})
	b.ReportAllocs()
	for b.Loop() {
		typeText(h, "a")
		if ti.GraphemeCount() > 200 {
			ti.SelectAll()
			press(h, "Backspace", 0)
		}
	}
}

func BenchmarkListScroll(b *testing.B) {
	tr, h, scr := newHost(b)
	items := make([]string, 100000)
	for i := range items {
		items[i] = "item"
	}
	l := TextList(func() []string { return items }, func(s string) string { return s }, ListOptions[string]{RowHeight: ui.Px(24), ID: "ls"})
	_ = scr.Add(l.Element().Height(ui.Px(400)))
	tr.Update()
	tr.Focus(l.Element())
	b.ReportAllocs()
	for b.Loop() {
		press(h, "ArrowDown", 0)
	}
}

func BenchmarkTableUpdate(b *testing.B) {
	tr, _, scr := newHost(b)
	rows := make([]string, 1000)
	for i := range rows {
		rows[i] = "r"
	}
	tb := NewTable([]Column[string]{{Title: "A", Cell: func(s string) string { return s }, Width: FlexWidth(1)}, {Title: "B", Cell: func(s string) string { return s }, Width: FixedWidth(ui.Px(80))}},
		func() []string { return rows }, TableOptions[string]{RowHeight: ui.Px(24), ID: "tb"})
	_ = scr.Add(tb.Element().Height(ui.Px(400)))
	tr.Update()
	b.ReportAllocs()
	for b.Loop() {
		tr.Update()
	}
}

func Example_textInput() {
	tr := ui.NewTree(ui.MonospaceMeasurer{})
	host := NewHost(tr, Theme(Light()))
	name := ""
	f := TextField(func() string { return name }, func(s string) { name = s }, Placeholder("Your name"), ID("name"))
	_ = tr.Root().Add(f.Element())
	_ = tr.SetViewport(400, 100, 1)
	tr.Update()
	tr.Focus(f.Element())
	host.Dispatch(&ui.Event{Kind: ui.TextInput, Text: "Ada"})
	host.Dispatch(&ui.Event{Kind: ui.KeyDown, Key: "ArrowLeft", Mods: ui.ModShift})
	host.Dispatch(&ui.Event{Kind: ui.TextInput, Text: "e"})
	fmt.Println(name, f.CaretIndex())
	// Output: Ade 3
}

// A button and a toggle over a flag: the required arguments come first, the
// optional ones are options.
func ExampleToggle() {
	tr := ui.NewTree(ui.MonospaceMeasurer{})
	host := NewHost(tr, Theme(Dark()), WithClipboard(&MemoryClipboard{}))
	on := false
	t := Toggle("Notifications", func() bool { return on }, func(v bool) { on = v }, ID("notify"))
	_ = tr.Root().Add(t, Button("Save", func() { fmt.Println("saved", on) }, ID("save"), Kind(ButtonPrimary)))
	_ = tr.SetViewport(400, 100, 1)
	tr.Update()
	click := func(id string) {
		e := tr.Find(id)
		r := e.Bounds()
		x, y := r.X+r.W/2, r.Y+r.H/2
		host.Dispatch(&ui.Event{Kind: ui.PointerMove, X: x, Y: y})
		host.Dispatch(&ui.Event{Kind: ui.PointerDown, X: x, Y: y})
		host.Dispatch(&ui.Event{Kind: ui.PointerUp, X: x, Y: y})
	}
	click("notify")
	click("save")
	// Output: saved true
}

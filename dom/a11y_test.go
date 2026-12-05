package dom

import (
	"testing"

	"recursiveai.org/go/oneui/changeset"
)

func TestRolesNamesStates(t *testing.T) {
	b := newBuilder(t)
	b.el(1, "button", "id", "b1")
	b.text(b.id, " Save\n  changes ")
	lab := b.el(1, "label", "for", "email")
	b.text(lab, "Email")
	b.el(1, "input", "id", "email", "type", "email", "required", "")
	b.el(1, "img", "id", "logo", "alt", "Company logo")
	b.el(1, "img", "id", "deco", "alt", "")
	b.el(1, "a", "id", "link", "href", "/x", "aria-label", "Home")
	b.el(1, "a", "id", "anchor")
	h := b.el(1, "h3", "id", "h")
	b.text(h, "Title")
	b.el(1, "div", "id", "lb", "aria-labelledby", "h b1")
	b.el(1, "input", "id", "cb", "type", "checkbox")
	b.el(1, "input", "id", "cb2", "type", "checkbox", "aria-label", "Mixed one")
	b.el(1, "div", "id", "sw", "role", "switch", "aria-checked", "true", "aria-label", "Dark")
	b.el(1, "button", "id", "tog", "aria-pressed", "mixed", "aria-expanded", "false", "aria-haspopup", "menu", "aria-label", "T")
	b.el(1, "div", "id", "pres", "role", "presentation")
	b.el(1, "div", "id", "presfocus", "role", "none", "tabindex", "0")
	b.el(1, "div", "id", "bogus", "role", "fancy")
	b.el(1, "div", "id", "fallback", "role", "fancy button")
	b.el(1, "details", "id", "det", "open", "")
	b.el(1, "progress", "id", "prog", "value", "0.25")
	b.el(1, "input", "id", "range", "type", "range", "min", "10", "max", "20", "value", "12")
	b.el(1, "nav", "id", "nav")
	b.el(1, "section", "id", "sec")
	b.el(1, "section", "id", "secn", "aria-label", "Docs")
	b.el(1, "header", "id", "top")
	fs := b.el(1, "fieldset", "id", "fs")
	lg := b.el(fs, "legend")
	b.text(lg, "Contact")
	b.el(1, "div", "id", "hid", "aria-hidden", "true")
	b.el(1, "input", "id", "ph", "placeholder", "Search")
	b.el(1, "button", "id", "ti", "title", "Tip")
	b.el(1, "p", "id", "desc", "aria-describedby", "h")
	b.flush()

	node := func(id string) *Node {
		n, err := b.d.Require("#" + id)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	roles := map[string]string{
		"b1": "button", "email": "textbox", "logo": "img", "deco": "presentation", "link": "link", "anchor": "generic", "h": "heading",
		"cb": "checkbox", "sw": "switch", "pres": "presentation", "presfocus": "generic", "bogus": "generic", "fallback": "button", "det": "group", "prog": "progressbar",
		"range": "slider", "nav": "navigation", "sec": "generic", "secn": "region", "top": "banner", "fs": "group",
	}
	for id, want := range roles {
		if got := b.d.Role(node(id)); got != want {
			t.Errorf("role of #%s = %q, want %q", id, got, want)
		}
	}
	names := map[string]string{
		"b1": "Save changes", "email": "Email", "logo": "Company logo", "link": "Home", "h": "Title", "lb": "Title Save changes",
		"cb2": "Mixed one", "sw": "Dark", "fs": "Contact", "ph": "Search", "ti": "Tip", "hid": "", "anchor": "",
	}
	for id, want := range names {
		if got := b.d.AccessibleName(node(id)); got != want {
			t.Errorf("name of #%s = %q, want %q", id, got, want)
		}
	}
	if got := b.d.AccessibleDescription(node("desc")); got != "Title" {
		t.Errorf("description = %q", got)
	}
	if got := b.d.AccessibleDescription(node("ti")); got != "" {
		t.Errorf("a title used for the name is not also the description: %q", got)
	}

	st := b.d.States(node("email"))
	if !st.Required || st.Disabled {
		t.Errorf("email states %+v", st)
	}
	if b.d.States(node("h")).Level != 3 {
		t.Error("heading level")
	}
	if got := b.d.States(node("cb")).Checked; got != False {
		t.Errorf("unchecked checkbox: %v", got)
	}
	_ = b.d.Click("#cb")
	if got := b.d.States(node("cb")).Checked; got != True {
		t.Errorf("checked checkbox: %v", got)
	}
	if got := b.d.States(node("sw")).Checked; got != True {
		t.Errorf("switch: %v", got)
	}
	tog := b.d.States(node("tog"))
	if tog.Pressed != Mixed || tog.Expanded != False || tog.HasPopup != "menu" {
		t.Errorf("toggle %+v", tog)
	}
	if got := b.d.States(node("det")).Expanded; got != True {
		t.Errorf("details open: %v", got)
	}
	if p := b.d.States(node("prog")); !p.HasRange || p.Now != 0.25 || p.Max != 1 {
		t.Errorf("progress %+v", p)
	}
	if r := b.d.States(node("range")); !r.HasRange || r.Min != 10 || r.Max != 20 || r.Now != 12 {
		t.Errorf("range %+v", r)
	}
	if !b.d.States(node("hid")).Hidden || !b.d.IsHidden(node("hid")) {
		t.Error("aria-hidden")
	}
	_ = b.d.Focus("#email")
	if !b.d.States(node("email")).Focused {
		t.Error("focused state")
	}

	found := b.d.FindByRole("button", "Save changes")
	if len(found) != 1 || found[0] != node("b1") {
		t.Errorf("FindByRole: %v", found)
	}
	tree := b.d.AccessibilityTree()
	var walk func([]*AXNode, int) int
	walk = func(ns []*AXNode, depth int) int {
		c := 0
		for _, n := range ns {
			if n.Role == "generic" || n.Role == "" {
				t.Errorf("generic node in the tree: %s", n.Node.Tag())
			}
			if n.States.Hidden {
				t.Errorf("hidden node in the tree: %s", n.Node.Tag())
			}
			c += 1 + walk(n.Children, depth+1)
		}
		return c
	}
	if walk(tree, 0) < 15 {
		t.Errorf("tree has %d nodes", walk(tree, 0))
	}
	// An unknown id and a text node have no accessible information.
	if b.d.Role(nil) != "" || b.d.AccessibleName(nil) != "" {
		t.Error("nil node")
	}
}

func TestAccNameCycleAndSelfReference(t *testing.T) {
	b := newBuilder(t)
	b.el(1, "div", "id", "a", "aria-labelledby", "b")
	b.el(1, "div", "id", "b", "aria-labelledby", "a", "aria-label", "B")
	b.el(1, "div", "id", "self", "aria-labelledby", "self", "aria-label", "me")
	b.flush()
	for id, want := range map[string]string{"a": "B", "self": "me"} {
		n, _ := b.d.Require("#" + id)
		if got := b.d.AccessibleName(n); got != want {
			t.Errorf("#%s = %q, want %q", id, got, want)
		}
	}
}

// FuzzCompile: no selector panics or hangs, and a compiled one can be matched against a document.
func FuzzCompile(f *testing.F) {
	for _, s := range []string{"a", "li:nth-child(2n+1) > a[href^='x' i], p:not(.a, #b)", "[", ":is(", "a\\", "*", "a ~ b + c d"} {
		f.Add(s)
	}
	b := newBuilder(f)
	p := b.el(1, "p", "class", "a", "id", "b")
	b.el(p, "a", "href", "xyz")
	b.flush()
	f.Fuzz(func(t *testing.T, s string) {
		sel, err := Compile(s)
		if err != nil {
			return
		}
		for n := range b.d.Elements() {
			sel.Match(n)
		}
	})
}

// FuzzApply: whatever decodes as a change set, applying it to a document returns an error or succeeds, never panics.
func FuzzApply(f *testing.F) {
	seed := changeset.ChangeSet{Version: 3, Sequence: 1, Changes: []changeset.Change{
		{Kind: changeset.CreateElement, Node: 2, Name: "div"},
		{Kind: changeset.CreateText, Node: 3, Value: "x"},
		{Kind: changeset.Insert, Node: 2, Other: 3},
		{Kind: changeset.Insert, Node: 1, Other: 2},
		{Kind: changeset.Focus, Node: 2},
		{Kind: changeset.ScrollTo, Node: 2, Name: "1", Value: "2"},
		{Kind: changeset.Move, Node: 1, Other: 2},
		{Kind: changeset.Remove, Node: 2},
	}}
	f.Add(seed.AppendBinary(nil))
	f.Fuzz(func(t *testing.T, data []byte) {
		cs, err := changeset.DecodeBinary(data, changeset.Limits{MaxBytes: 1 << 16, MaxChanges: 256, MaxString: 256})
		if err != nil {
			return
		}
		d := New()
		cs.Sequence = 1
		_ = d.Apply(cs)
		_ = d.HTML()
		_ = d.AccessibilityTree()
	})
}

func BenchmarkQuery(b *testing.B) {
	bb := newBuilder(b)
	ul := bb.el(1, "ul", "class", "list")
	for i := 0; i < 1000; i++ {
		li := bb.el(ul, "li", "class", "item")
		bb.el(li, "a", "href", "#")
	}
	bb.flush()
	b.Run("class", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ns, _ := bb.d.QueryAll(".item")
			if len(ns) != 1000 {
				b.Fatal(len(ns))
			}
		}
	})
	b.Run("descendant", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ns, _ := bb.d.QueryAll("ul.list > li a[href]")
			if len(ns) != 1000 {
				b.Fatal(len(ns))
			}
		}
	})
	b.Run("first", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if n, _ := bb.d.Query("li:last-child a"); n == nil {
				b.Fatal("none")
			}
		}
	})
	b.Run("compile", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := Compile("ul.list > li:nth-child(2n+1) a[href^='#']"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkApply(b *testing.B) {
	b.ReportAllocs()
	var changes []changeset.Change
	id := changeset.NodeID(1)
	changes = append(changes, changeset.Change{Kind: changeset.CreateElement, Node: 2, Name: "ul"})
	id = 2
	for i := 0; i < 100; i++ {
		id++
		changes = append(changes, changeset.Change{Kind: changeset.CreateElement, Node: id, Name: "li"},
			changeset.Change{Kind: changeset.SetAttribute, Node: id, Name: "class", Value: "item"},
			changeset.Change{Kind: changeset.Insert, Node: 2, Other: id})
	}
	changes = append(changes, changeset.Change{Kind: changeset.Insert, Node: 1, Other: 2})
	for b.Loop() {
		d := New()
		if err := d.Apply(changeset.ChangeSet{Version: 3, Sequence: 1, Changes: changes}); err != nil {
			b.Fatal(err)
		}
	}
}

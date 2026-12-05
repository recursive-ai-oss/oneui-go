package ui

import "testing"

// A hidden subtree has no focusable elements, but the siblings after it still do.
func TestMoveFocusSkipsHiddenSubtree(t *testing.T) {
	tr := NewTree(MonospaceMeasurer{})
	hidden := NewElement("Box").SetVisible(false)
	_ = hidden.Add(NewElement("Button").Focusable(true))
	b := NewElement("Button").Named("b").Focusable(true)
	_ = tr.Root().Add(hidden, b)
	if err := tr.SetViewport(200, 100, 1); err != nil {
		t.Fatal(err)
	}
	tr.Update()
	if !tr.MoveFocus(NavNext) || tr.Focused() != b {
		t.Fatalf("MoveFocus(NavNext) focused %v, want b", tr.Focused())
	}
}

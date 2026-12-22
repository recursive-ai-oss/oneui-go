package ui

import (
	"testing"
)

// The keywords of CSS UI 4 section 5.1 parse, and pointer is Hand.
func TestCursorShapes(t *testing.T) {
	for s, want := range map[string]CursorShape{
		"hand": CursorHand, "pointer": CursorHand, "Auto": CursorAuto, "not-allowed": CursorNotAllowed,
		"NotAllowed": CursorNotAllowed, "col-resize": CursorColResize, "ns-resize": CursorNsResize, "zoom-out": CursorZoomOut,
	} {
		if got, err := ParseCursorShape(s); err != nil || got != want {
			t.Errorf("%q: %v %v, want %v", s, got, err, want)
		}
	}
}

// The auto cursor is the text beam over a text field and the arrow elsewhere;
// an explicit keyword, inherited or not, wins.
func TestCursorAutoResolves(t *testing.T) {
	field := Box().Width(Px(40)).Height(Px(20)).SetAcceptsText(true)
	plain := Box().Width(Px(40)).Height(Px(20))
	set := Box().Width(Px(40)).Height(Px(20)).SetAcceptsText(true)
	set.Style(func(s *Style) { s.Cursor(CursorDefault) })
	root := Box().Column().Width(Px(40))
	_ = root.Add(field, plain, set)
	tr := newTestTree(t, root)
	tr.Update()
	for i, want := range []CursorShape{CursorText, CursorDefault, CursorDefault} {
		tr.Dispatch(&Event{Kind: PointerMove, X: 5, Y: float64(i*20 + 5)})
		if got := tr.Cursor(); got != want {
			t.Errorf("row %d: cursor %v, want %v", i, got, want)
		}
	}
}

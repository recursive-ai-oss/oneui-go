package ui

import (
	"testing"
)

func newTestTree(t testing.TB, root ...*Element) *Tree {
	t.Helper()
	tr := NewTree(MonospaceMeasurer{})
	if err := tr.SetViewport(400, 300, 1); err != nil {
		t.Fatal(err)
	}
	if err := tr.Root().Add(root...); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestCascadeSpecificityAndOrder(t *testing.T) {
	a := Box().Named("a").Class("x")
	tr := newTestTree(t, a)
	s1 := NewStyleSheet()
	if err := s1.Rule(".x", func(s *Style) { s.Background(RGB(0x112233)) }); err != nil {
		t.Fatal(err)
	}
	if err := s1.Rule("#a", func(s *Style) { s.Background(RGB(0x445566)) }); err != nil {
		t.Fatal(err)
	}
	tr.AddStyleSheet(s1)
	tr.Update()
	if got := a.Computed().Get("background-color"); got != "#445566" {
		t.Fatalf("id rule must beat class rule, got %s", got)
	}
	// An equal-specificity rule in a later sheet wins.
	s2 := NewStyleSheet()
	_ = s2.Rule("#a", func(s *Style) { s.Background(RGB(0x778899)) })
	tr.AddStyleSheet(s2)
	tr.Update()
	if got := a.Computed().Get("background-color"); got != "#778899" {
		t.Fatalf("later sheet must win a tie, got %s", got)
	}
	// An inline style beats every sheet.
	a.Background(RGB(0xaabbcc))
	tr.Update()
	if got := a.Computed().Get("background-color"); got != "#aabbcc" {
		t.Fatalf("inline style must win, got %s", got)
	}
}

func TestCascadeInheritsTextColor(t *testing.T) {
	child := Label("hi")
	parent := Column().TextColor(RGB(0x102030))
	if err := parent.Add(child); err != nil {
		t.Fatal(err)
	}
	tr := newTestTree(t, parent)
	tr.Update()
	if got := child.Computed().Get("color"); got != "#102030" {
		t.Fatalf("color must inherit, got %s", got)
	}
}

func TestSelectorErrors(t *testing.T) {
	s := NewStyleSheet()
	if err := s.Rule("a >", func(*Style) {}); err == nil {
		t.Fatal("dangling combinator must fail")
	}
}

func TestFlexLayoutGrowAndGap(t *testing.T) {
	a := Box().Named("a").Width(Px(50)).Height(Px(20))
	b := Box().Named("b").Grow(1).Height(Px(20))
	c := Box().Named("c").Grow(3).Height(Px(20))
	row := Row().Named("row").Width(Px(400)).Gap(Px(10))
	_ = row.Add(a, b, c)
	tr := newTestTree(t, row)
	tr.Update()
	// 400 - 50 - 2*10 gap = 330 free, shared 1:3.
	if got := b.Bounds().W; got != 82.5 {
		t.Fatalf("b width = %v, want 82.5", got)
	}
	if got := c.Bounds().W; got != 247.5 {
		t.Fatalf("c width = %v, want 247.5", got)
	}
	if got := c.Bounds().X; got != 50+10+82.5+10 {
		t.Fatalf("c x = %v", got)
	}
}

func TestFlexLayoutColumnPaddingPercent(t *testing.T) {
	inner := Box().Named("in").Width(Percent(50)).Height(Px(10))
	outer := Column().Named("out").Width(Px(200)).Height(Px(100)).Padding(Px(10))
	_ = outer.Add(inner)
	tr := newTestTree(t, outer)
	tr.Update()
	// A percentage resolves against the content box (200 - 2*10), padding offsets the child.
	if got := inner.Bounds(); got.W != 90 || got.X != 10 || got.Y != 10 {
		t.Fatalf("inner = %+v", got)
	}
}

func TestHitTestTopmostAndPointerEvents(t *testing.T) {
	back := Box().Named("back").Width(Px(100)).Height(Px(100))
	front := Box().Named("front").Width(Px(50)).Height(Px(50))
	_ = back.Add(front)
	tr := newTestTree(t, back)
	tr.Update()
	if h := tr.HitTest(10, 10); h != front {
		t.Fatalf("hit = %v, want front", h)
	}
	if h := tr.HitTest(75, 75); h != back {
		t.Fatalf("hit = %v, want back", h)
	}
	if h := tr.HitTest(350, 250); h == front || h == back {
		t.Fatalf("outside hit returned %v", h)
	}
	front.Style(func(s *Style) { s.PointerEvents(PointerNone) })
	tr.Update()
	if h := tr.HitTest(10, 10); h != back {
		t.Fatalf("pointer-events none must fall through, got %v", h)
	}
}

func TestClickBubblesAndConsumes(t *testing.T) {
	var log []string
	inner := Box().Named("inner").Width(Px(40)).Height(Px(40)).OnClick(func() { log = append(log, "inner") })
	outer := Box().Named("outer").Width(Px(100)).Height(Px(100)).OnClick(func() { log = append(log, "outer") })
	_ = outer.Add(inner)
	tr := newTestTree(t, outer)
	tr.Update()
	tr.Dispatch(&Event{Kind: PointerMove, X: 5, Y: 5})
	tr.Dispatch(&Event{Kind: PointerDown, X: 5, Y: 5})
	tr.Dispatch(&Event{Kind: PointerUp, X: 5, Y: 5})
	if len(log) == 0 || log[0] != "inner" {
		t.Fatalf("click log = %v", log)
	}
}

func TestFocusOrderAndMove(t *testing.T) {
	a := Box().Named("a").Width(Px(10)).Height(Px(10)).Focusable(true)
	b := Box().Named("b").Width(Px(10)).Height(Px(10)).Focusable(true)
	off := Box().Named("off").Width(Px(10)).Height(Px(10))
	var focused, blurred []string
	a.OnFocus(func() { focused = append(focused, "a") }).OnBlur(func() { blurred = append(blurred, "a") })
	b.OnFocus(func() { focused = append(focused, "b") })
	col := Column()
	_ = col.Add(a, off, b)
	tr := newTestTree(t, col)
	tr.Update()
	if !tr.Focus(a) || tr.Focused() != a {
		t.Fatal("focus a failed")
	}
	if tr.Focus(off) {
		t.Fatal("non-focusable element took focus")
	}
	if !tr.MoveFocus(NavNext) || tr.Focused() != b {
		t.Fatalf("next focus = %v", tr.Focused())
	}
	if len(blurred) != 1 || len(focused) != 2 {
		t.Fatalf("focus/blur events: %v %v", focused, blurred)
	}
}

func TestDisplayListOrderAndText(t *testing.T) {
	l := Label("hello").Named("l").Background(RGB(0xff0000))
	tr := newTestTree(t, l)
	dl := tr.Frame()
	var rect, text int = -1, -1
	for i, c := range dl.Commands {
		if c.Source == l && c.Kind == DrawRect && rect < 0 {
			rect = i
		}
		if c.Source == l && c.Kind == DrawText {
			text = i
		}
	}
	if rect < 0 || text < 0 || rect > text {
		t.Fatalf("background (%d) must precede text (%d)", rect, text)
	}
	if len(dl.TextRuns) == 0 {
		t.Fatal("no text run")
	}
}

func TestScrollClamps(t *testing.T) {
	big := Box().Width(Px(100)).Height(Px(500))
	sc := Box().Named("sc").Width(Px(100)).Height(Px(100)).Style(func(s *Style) { s.Overflow(OverflowVisible, OverflowScroll) })
	_ = sc.Add(big)
	tr := newTestTree(t, sc)
	tr.Update()
	sc.ScrollTo(0, 9999)
	if got := sc.Scroll().Y; got != 400 {
		t.Fatalf("scroll y = %v, want 400", got)
	}
}

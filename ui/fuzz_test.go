package ui

import "testing"

// A selector from a style-sheet rule is untrusted text: it must parse or return an error.
func FuzzStyleSheetRule(f *testing.F) {
	for _, s := range []string{".a", "#b > .c", "a:first-child", "Box.x:not(.y), Label", ":nth-child(2n+1)", "a >", "[", ":not(", "", "*"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, sel string) {
		sh := NewStyleSheet()
		if err := sh.Rule(sel, func(s *Style) { s.Grow(1) }); err != nil {
			return
		}
		tr := NewTree(MonospaceMeasurer{})
		_ = tr.Root().Add(Box().Class("a").Named("b"))
		tr.AddStyleSheet(sh)
		tr.Update()
	})
}

func FuzzParseLength(f *testing.F) {
	for _, s := range []string{"10px", "50%", "auto", "1e999px", "-", "", "1.5.5em"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { _, _ = ParseLength(s) })
}

func FuzzParseEasing(f *testing.F) {
	for _, s := range []string{"linear", "cubic-bezier(0.1,0.2,0.3,0.4)", "steps(4,end)", "ease-in-out", "cubic-bezier(", "steps(0)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if e, err := ParseEasing(s); err == nil {
			_ = e.Evaluate(0.5)
		}
	})
}

func FuzzHex(f *testing.F) {
	for _, s := range []string{"#fff", "#112233", "#11223344", "", "#", "#gg"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { _, _ = Hex(s) })
}

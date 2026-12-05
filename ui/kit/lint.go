package kit

import "recursiveai.org/go/oneui/ui"

// ContrastCheck is one foreground/background pair a lint compared against a
// WCAG 2.x minimum. Foreground and Background are token names;
// ForegroundColor and BackgroundColor are their hex values, empty when the
// token is undefined (which always fails).
type ContrastCheck struct {
	Name, Foreground, Background     string
	ForegroundColor, BackgroundColor string
	Ratio, Required                  float64
	Passed                           bool
	Kind                             string // "text" or "indicator"
}

// LintReport is the outcome of [Lint]: every check made and those that failed.
type LintReport struct {
	Passed   bool
	Checked  int
	Failures []ContrastCheck
	Checks   []ContrastCheck
}

type pair struct{ fg, bg, kind string }

var lintPairs = func() []pair {
	var p []pair
	for _, bg := range []string{"bg", "panel", "raised", "field", "hover", "active", "select"} {
		p = append(p, pair{"text", bg, "text"})
	}
	for _, bg := range []string{"bg", "panel", "raised"} {
		p = append(p, pair{"muted", bg, "text"})
	}
	p = append(p, pair{"accent-text", "accent", "text"}, pair{"danger-text", "danger", "text"},
		pair{"focus", "bg", "indicator"}, pair{"focus", "panel", "indicator"}, pair{"accent", "bg", "indicator"})
	return p
}()

// Lint checks a token set for readable text and visible indicators against
// the WCAG 2.x minimums ([ui.ContrastTextAA], [ui.ContrastIndicatorAA]).
func Lint(t Tokens) LintReport {
	return LintFunc(func(name string) (ui.Color, bool) {
		for _, n := range colorTokens {
			if n.css == name {
				return *n.col(&t), true
			}
		}
		return ui.Color{}, false
	})
}

// LintTree lints the colour tokens the tree's style sheets define at the root.
func LintTree(t *ui.Tree) LintReport {
	t.Update()
	return LintFunc(t.TryColorToken)
}

// LintFunc lints tokens looked up by CSS name, such as "--kit-text". A token
// the lookup does not know fails every check it takes part in, and so does a
// pair of equal colours.
func LintFunc(lookup func(name string) (ui.Color, bool)) LintReport {
	var r LintReport
	for _, p := range lintPairs {
		c := ContrastCheck{Name: p.fg + " on " + p.bg, Foreground: "--kit-" + p.fg, Background: "--kit-" + p.bg, Kind: p.kind, Required: ui.ContrastTextAA}
		if p.kind == "indicator" {
			c.Required = ui.ContrastIndicatorAA
		}
		fg, ok1 := lookup(c.Foreground)
		bg, ok2 := lookup(c.Background)
		if ok1 {
			c.ForegroundColor = fg.String()
		}
		if ok2 {
			c.BackgroundColor = bg.String()
		}
		if ok1 && ok2 {
			c.Ratio = ui.ContrastRatio(fg, ui.Over(bg, ui.White))
			c.Passed = c.Ratio >= c.Required && fg != bg
		}
		r.Checks = append(r.Checks, c)
		if !c.Passed {
			r.Failures = append(r.Failures, c)
		}
	}
	r.Checked = len(r.Checks)
	r.Passed = len(r.Failures) == 0
	return r
}

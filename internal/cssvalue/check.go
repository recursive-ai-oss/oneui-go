package cssvalue

import (
	"slices"
	"sort"
	"strings"
)

// accepted are values the renderer or browsers take that the specification
// table does not list, by property: the renderer's extensions, legacy keywords
// and the non-standard window regions.
var accepted = map[string]string{
	"app-region":         "none | drag | no-drag",
	"-webkit-app-region": "none | drag | no-drag",
	"cursor":             "[ <cursor-image>, ]* hand",
	"overflow":           "[ overlay | visible | hidden | clip | scroll | auto ]{1,2}",
	"overflow-x":         "overlay",
	"overflow-y":         "overlay",
	"overflow-block":     "overlay",
	"ruby-overhang":      "none",
	"font-size":          "<percentage>",
	// Keywords the specification wants beside a length or a number.
	"text-indent":        "[ hanging || each-line ]",
	"border-image-slice": "fill",
	"overflow-inline":    "overlay",
}

// typeOverrides replace definitions the merged table gets incomplete: <paint>
// loses the colour forms of SVG 2.
var typeOverrides = map[string]string{
	"paint": "none | <color> | <url> [ none | <color> ]? | context-fill | context-stroke | <image> | <svg-paint>",
	// Images that CSS Images 4 and CSS Color 5 define elsewhere.
	"image": "<url> | <image()> | <image-set()> | <cross-fade()> | <element()> | <gradient> | <paint()> | <light-dark()>",
}

// functionOverrides give the ranges the prose of the specifications states
// and the table leaves out (Filter Effects 1, CSS Easing 2).
var functionOverrides = map[string]string{
	"blur":  "blur( <length [0,∞]>? )",
	"steps": "steps( <integer [1,∞]>, <step-position>? )",
}

// Result is why a value was rejected.
type Result struct {
	// Token is the part of the value that did not match, as written.
	Token string
	// Reason says what is wrong with Token when that is plain ("malformed hex
	// colour", "unknown unit"), or is empty.
	Reason string
	// Definition is the value definition of the property.
	Definition string
	// Keywords are the keywords the property takes where Token stands, sorted.
	Keywords []string
}

// Check reports whether value can be a value of property, which is in lower
// case. A property without a definition takes any value, as does anything the
// check cannot decide: substitution functions, escapes, vendor keywords and
// values past its limits.
func Check(property, value string) (Result, bool) {
	def, ok := propertySyntax[property]
	extra, more := accepted[property]
	if !ok && !more {
		return Result{}, true
	}
	toks, ok2 := tokenize(value)
	if !ok2 || len(toks) == 0 || undecidable(toks, 0) {
		return Result{}, true
	}
	if len(toks) == 1 && toks[0].kind == tIdent && cssWide[strings.ToLower(toks[0].text)] {
		return Result{}, true
	}
	m := &matcher{toks: toks}
	for i, d := range []string{def, extra} {
		if d == "" {
			continue
		}
		g := definition([]string{"'", "="}[i]+property, d)
		if g == nil || slices.Contains(m.ends(g, []int{0}), len(toks)) || m.gave {
			return Result{}, true
		}
	}
	if def == "" {
		def = extra
	}
	r := Result{Definition: def}
	bad := m.far
	// An unknown unit or a malformed colour is what is wrong wherever it stands.
	for i := range toks {
		t := &toks[i]
		switch {
		case t.kind == tHash && !hexColor(t):
			r.Reason, bad = "malformed hex colour", t
		case t.kind == tDimension && !knownUnit(t.unit):
			r.Reason, bad = "unknown unit", t
		}
	}
	if bad != nil {
		r.Token = bad.text
		if bad.kind == tFunction {
			r.Token += "()"
		}
		if bad == m.far {
			k := slices.Clone(m.words)
			sort.Strings(k)
			r.Keywords = slices.Compact(k)
		}
	}
	return r, false
}

func knownUnit(u string) bool {
	for _, m := range dimensionUnits {
		if m[u] {
			return true
		}
	}
	return false
}

// undecidable reports whether toks holds a substitution function or a vendor
// keyword, which the definitions say nothing about.
func undecidable(toks []token, depth int) bool {
	for i := range toks {
		t := &toks[i]
		switch t.kind {
		case tFunction:
			if substitutions[t.text] || strings.HasPrefix(t.text, "-") || depth > maxNest || undecidable(t.args, depth+1) {
				return true
			}
		case tIdent:
			if len(t.text) > 1 && t.text[0] == '-' && t.text[1] != '-' {
				return true
			}
		}
	}
	return false
}

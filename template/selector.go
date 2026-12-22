package template

import "strings"

// pseudoClasses and pseudoElements are the ones a component stylesheet may use
// (Selectors 4, CSS Pseudo-Elements 4, CSS Overflow 5): those the renderer's
// selector parser knows, less the ones that need a shadow tree, a view
// transition or timed text. host is kept because earlier versions accepted it.
var pseudoClasses = setOf("active any-link autofill buffering checked default defined disabled empty enabled even-less-good " +
	"first-child first-of-type focus focus-visible focus-within fullscreen heading hover in-range indeterminate invalid " +
	"last-child last-of-type link local-link modal muted only-child only-of-type open optimum optional out-of-range paused " +
	"picture-in-picture placeholder-shown playing popover-open read-only read-write required root scope seeking stalled " +
	"suboptimum target target-within target-current user-invalid user-valid valid visited volume-locked " +
	"not is where has nth-child nth-last-child nth-of-type nth-last-of-type lang dir state global host")

var pseudoElements = setOf("before after first-line first-letter marker placeholder selection backdrop file-selector-button " +
	"spelling-error grammar-error slider-thumb slider-track slider-fill scroll-button scroll-marker scroll-marker-group")

// functionalPseudos take an argument in parentheses; the others take none.
var functionalPseudos = setOf("not is where has nth-child nth-last-child nth-of-type nth-last-of-type lang dir state global scroll-button")

// scrollDirections are the arguments of ::scroll-button() (CSS Overflow 5).
var scrollDirections = setOf("* up down left right block-start block-end inline-start inline-end prev next")

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// pseudo is one pseudo-class or pseudo-element of a selector.
type pseudo struct {
	off, end int // of the first ':' and after the name and argument
	element  bool
	name     string // lower case
	hasArg   bool
	arg      string
	argOff   int
	inArg    bool // inside the argument of another pseudo-class
}

// maxArgumentDepth bounds how deep arguments are told apart; finding the end of
// each would otherwise be quadratic in the nesting.
const maxArgumentDepth = 32

// forPseudos calls f for every pseudo-class and pseudo-element of sel in source
// order, including those inside the arguments of others.
func forPseudos(sel string, f func(pseudo)) {
	var open []int // offsets after the ')' of the enclosing pseudo arguments
	for i := 0; i < len(sel); i++ {
		for len(open) > 0 && i >= open[len(open)-1] {
			open = open[:len(open)-1]
		}
		switch sel[i] {
		case '"', '\'':
			i = skipString(sel, i)
		case '\\':
			i++
		case '[':
			for i++; i < len(sel) && sel[i] != ']'; i++ {
				if sel[i] == '"' || sel[i] == '\'' {
					i = skipString(sel, i)
				} else if sel[i] == '\\' {
					i++
				}
			}
		case ':':
			p := pseudo{off: i, inArg: len(open) > 0}
			j := i + 1
			if j < len(sel) && sel[j] == ':' {
				p.element = true
				j++
			}
			k := j
			for k < len(sel) && isIdentChar(sel[k]) {
				k++
			}
			p.name = strings.ToLower(sel[j:k])
			p.end = k
			if k < len(sel) && sel[k] == '(' && len(open) >= maxArgumentDepth {
				p.hasArg, p.argOff = true, k+1
			} else if k < len(sel) && sel[k] == '(' {
				e := closeParen(sel, k)
				p.hasArg, p.argOff = true, k+1
				p.arg = sel[k+1 : e]
				p.end = min(e+1, len(sel))
				open = append(open, p.end)
			}
			if !p.element && !p.hasArg && (p.name == "before" || p.name == "after" || p.name == "first-line" || p.name == "first-letter") {
				p.element = true // the one-colon spelling CSS 2 allows
			}
			f(p)
			i = k - 1
		}
	}
}

// skipString returns the offset of the quote closing the string opened at i.
func skipString(s string, i int) int {
	q := s[i]
	for i++; i < len(s) && s[i] != q; i++ {
		if s[i] == '\\' {
			i++
		}
	}
	return i
}

// closeParen returns the offset of the ')' matching the '(' at i, or len(s).
func closeParen(s string, i int) int {
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		case '"', '\'':
			i = skipString(s, i)
		case '\\':
			i++
		}
	}
	return len(s)
}

// checkSelector reports unknown pseudo-classes and pseudo-elements in a
// selector list that starts at byte offset base.
func (p *cssParser) checkSelector(base int, sel string) {
	forPseudos(sel, func(ps pseudo) {
		ok := pseudoClasses[ps.name]
		kind, colons := "class", ":"
		if ps.element {
			ok = pseudoElements[ps.name]
			kind, colons = "element", "::"
		}
		switch {
		case !ok:
			p.fail(base+ps.off, "OUI0103", "unsupported pseudo-"+kind+" "+colons+ps.name+" in a component stylesheet")
		case ps.element && ps.name == "scroll-button" && !scrollDirections[strings.ToLower(strings.TrimSpace(ps.arg))]:
			p.fail(base+ps.off, "OUI0103", "::scroll-button() takes up, down, left, right, block-start, block-end, inline-start, inline-end, prev, next or *")
		}
	})
}

// selectorProblem returns what the selector list sel breaks of the rules for
// where a pseudo-class or pseudo-element may stand (Selectors 4 section 3.6),
// and the offset of the offending part, or "".
func selectorProblem(sel string) (off int, msg string) {
	for _, part := range splitSelectorList(sel) {
		var element *pseudo // the last pseudo-element of this selector
		end := -1           // where the part after it must continue
		forPseudos(part.text, func(ps pseudo) {
			if msg != "" {
				return
			}
			fail := func(m string) { off, msg = part.off+ps.off, m }
			colons := ":"
			if ps.element {
				colons = "::"
			}
			switch {
			case functionalPseudos[ps.name] && !ps.hasArg:
				fail(colons + ps.name + " needs an argument")
			case !functionalPseudos[ps.name] && ps.hasArg && ps.name != "host" && (pseudoClasses[ps.name] || pseudoElements[ps.name]):
				fail(colons + ps.name + " takes no argument")
			case ps.name == "host" && !ps.element:
				fail(":host has no effect: components have no shadow tree")
			case ps.inArg:
				if ps.element {
					fail("a pseudo-element cannot stand inside another selector's argument")
				}
			case ps.element:
				if element != nil && !(ps.name == "marker" && (element.name == "before" || element.name == "after")) {
					fail("::" + ps.name + " cannot follow ::" + element.name)
					return
				}
				if element != nil && ps.off != end {
					fail("nothing but pseudo-classes may follow ::" + element.name)
					return
				}
				c := ps
				element, end = &c, ps.end
			case element != nil:
				ok := false
				switch ps.name {
				case "hover", "active", "focus", "focus-visible", "focus-within", "target", "target-within":
					ok = true
				case "enabled", "disabled":
					ok = element.name == "scroll-button"
				case "target-current":
					ok = element.name == "scroll-marker"
				}
				if !ok || ps.off != end {
					fail(":" + ps.name + " cannot follow ::" + element.name)
					return
				}
				end = ps.end
			}
		})
		if msg != "" {
			return off, msg
		}
		if element != nil && strings.TrimSpace(part.text[end:]) != "" {
			rest := part.text[end:]
			return part.off + end + len(rest) - len(strings.TrimLeft(rest, " \t\r\n\f")), "nothing but pseudo-classes may follow ::" + element.name
		}
	}
	return 0, ""
}

// subjectElement returns the pseudo-element a complex selector styles, or "".
func subjectElement(sel string) string {
	name := ""
	forPseudos(sel, func(ps pseudo) {
		if ps.element && !ps.inArg {
			name = ps.name
		}
	})
	return name
}

type selectorPart struct {
	off  int
	text string
}

// splitSelectorList splits a selector list at its top-level commas, trimming
// each selector.
func splitSelectorList(s string) []selectorPart {
	var out []selectorPart
	depth, start := 0, 0
	add := func(end int) {
		t := strings.TrimSpace(s[start:end])
		lead := len(s[start:end]) - len(strings.TrimLeft(s[start:end], " \t\r\n\f"))
		out = append(out, selectorPart{start + lead, t})
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '"', '\'':
			i = skipString(s, i)
		case '\\':
			i++
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				e := strings.Index(s[i+2:], "*/")
				if e < 0 {
					i = len(s)
				} else {
					i += e + 3
				}
			}
		case ',':
			if depth <= 0 {
				add(i)
				start = i + 1
			}
		}
	}
	add(len(s))
	return out
}

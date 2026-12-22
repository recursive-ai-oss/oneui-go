package template

import "strings"

// maxNestedList and maxNestedTotal bound what resolving nested selectors may
// write: every "&" repeats the parent's selector list, so a few levels of
// "& & &" would otherwise grow without limit.
const (
	maxNestedList  = 1 << 16
	maxNestedTotal = 1 << 22
)

// resolveNested returns the selector list a nested rule's prelude stands for
// under the resolved parent list (CSS Nesting 1 section 4). ok is false when the
// result would be longer than maxNestedList.
//
// "&" is the parent as written where it starts a selector and :is(parent)
// elsewhere and when the parent is a list. A list holding a pseudo-element or
// :global(), which :is() cannot carry, is repeated once per parent instead.
func resolveNested(parent, child string) (string, bool) {
	parents := splitSelectorList(parent)
	each := false
	for _, pp := range parents {
		if subjectElement(pp.text) != "" || strings.Contains(pp.text, ":global(") {
			each = len(parents) > 1
		}
	}
	var out []string
	total := 0
	for _, c := range splitSelectorList(child) {
		amps := ampersands(c.text)
		refs := []string{parent}
		if each {
			refs = refs[:0]
			for _, pp := range parents {
				refs = append(refs, pp.text)
			}
		}
		for _, ref := range refs {
			single := each || len(parents) == 1
			size := total + len(c.text) + (len(amps)+1)*(len(ref)+6)
			if size > maxNestedList {
				return "", false
			}
			is := ref
			if !single {
				is = ":is(" + ref + ")"
			}
			var b strings.Builder
			if len(amps) == 0 {
				b.WriteString(is)
				b.WriteByte(' ')
				b.WriteString(c.text)
			} else {
				at := 0
				for _, a := range amps {
					b.WriteString(c.text[at:a])
					switch {
					case single && a == 0:
						b.WriteString(ref)
					case subjectElement(ref) != "":
						b.WriteString(ref)
					default:
						b.WriteString(":is(" + ref + ")")
					}
					at = a + 1
				}
				b.WriteString(c.text[at:])
			}
			out = append(out, b.String())
			total += b.Len() + 2
		}
	}
	return strings.Join(out, ", "), true
}

// ampersands returns the offsets of the nesting selectors of s.
func ampersands(s string) []int {
	var at []int
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = skipString(s, i)
		case '\\':
			i++
		case '&':
			at = append(at, i)
		}
	}
	return at
}

// checkExpansion reports the nested rules that cannot be resolved: one that
// does not start from "&" under a pseudo-element, and a sheet whose selectors
// grow past the limits.
func (p *cssParser) checkExpansion(rules []*Rule) {
	total := 0
	var walk func(r *Rule, parent string) bool
	walk = func(r *Rule, parent string) bool {
		for _, n := range r.Rules {
			sel := parent
			// Reading the parent once for every child has to be counted too.
			if total += len(parent); total > maxNestedTotal {
				p.fail(n.PreludeO, "OUI0100", "nested selectors expand too far")
				return false
			}
			if n.At == "" {
				if parent != "" {
					for _, pp := range splitSelectorList(parent) {
						if subjectElement(pp.text) == "" {
							continue
						}
						for _, c := range splitSelectorList(n.Prelude) {
							if !strings.HasPrefix(c.text, "&") {
								p.fail(n.PreludeO, "OUI0103", "a rule nested under a pseudo-element has to start from &")
								return false
							}
						}
					}
					var ok bool
					if sel, ok = resolveNested(parent, n.Prelude); !ok {
						p.fail(n.PreludeO, "OUI0100", "nested selectors expand too far")
						return false
					}
					if total += len(sel); total > maxNestedTotal {
						p.fail(n.PreludeO, "OUI0100", "nested selectors expand too far")
						return false
					}
				} else {
					sel = n.Prelude
				}
			}
			// Declarations between nested rules are each written under the selector.
			if len(n.Rules) > 0 && n.At != "keyframes" {
				if total += len(sel) * min(len(n.Decls), len(n.Rules)+1); total > maxNestedTotal || len(sel) > maxNestedList {
					p.fail(n.PreludeO, "OUI0100", "nested selectors expand too far")
					return false
				}
			}
			if n.At == "keyframes" {
				continue
			}
			if !walk(n, sel) {
				return false
			}
		}
		return true
	}
	walk(&Rule{Rules: rules}, "")
}

// flatten writes a style rule with nested rules as the sequence of plain rules
// it stands for, scoped with attr. Declarations after a nested rule follow it,
// as CSS Nesting orders them.
func flatten(b *strings.Builder, r *Rule, sel, attr string, budget *int) {
	decls := r.Decls
	rules := r.Rules
	// The budget stops a sheet that ParseCSS rejected from growing without limit.
	for (len(decls) > 0 || len(rules) > 0) && *budget > 0 {
		*budget -= len(sel) + 1
		n := 0
		for n < len(decls) && (len(rules) == 0 || decls[n].Pos.Offset < rules[0].Start.Offset) {
			n++
		}
		if n > 0 {
			newline(b)
			b.WriteString(scopeList(sel, attr))
			b.WriteString(" {")
			for _, d := range decls[:n] {
				b.WriteString(" " + d.Name + ": " + d.Value)
				if d.Important {
					b.WriteString(" !important")
				}
				b.WriteByte(';')
			}
			b.WriteString(" }")
			decls = decls[n:]
			continue
		}
		child := rules[0]
		rules = rules[1:]
		if child.At == "" {
			if resolved, ok := resolveNested(sel, child.Prelude); ok {
				flatten(b, child, resolved, attr, budget)
			}
			continue
		}
		var inner strings.Builder
		flatten(&inner, child, sel, attr, budget)
		if inner.Len() > 0 {
			newline(b)
			b.WriteString("@" + child.At)
			if child.Prelude != "" {
				b.WriteString(" " + child.Prelude)
			}
			b.WriteString(" {\n" + inner.String() + "\n}")
		}
	}
}

func newline(b *strings.Builder) {
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
}

// Lint reports what [ParseCSS] accepts for compatibility with earlier versions
// and a browser or the renderer would not apply: a pseudo-class or
// pseudo-element where none may stand and "&" outside any rule (OUI0103), and a
// declaration that does not apply to the pseudo-element its rule styles
// (OUI0104). sheet is the result of ParseCSS(src). The generator reports these
// as warnings, or as errors in strict mode.
func Lint(src string, sheet *Sheet) []*Error {
	p := &cssParser{src: src, lines: lineStarts(src)}
	total := 0
	var walk func(rs []*Rule, parent string)
	walk = func(rs []*Rule, parent string) {
		for _, r := range rs {
			switch {
			case r.At == "":
				if total += len(parent); total > maxNestedTotal || r.PreludeO+len(r.Prelude) > len(src) {
					continue
				}
				if off, msg := selectorProblem(r.Prelude); msg != "" {
					p.fail(r.PreludeO+off, "OUI0103", msg)
				}
				sel := r.Prelude
				if parent != "" {
					var ok bool
					if sel, ok = resolveNested(parent, r.Prelude); !ok {
						continue
					}
					if total += len(sel); total > maxNestedTotal {
						return
					}
				} else if a := ampersands(r.Prelude); len(a) > 0 {
					p.fail(r.PreludeO+a[0], "OUI0103", "& has no parent rule here")
				}
				p.lintDecls(r.Decls, sel)
				walk(r.Rules, sel)
			case groupingAt[r.At]:
				if parent != "" {
					p.lintDecls(r.Decls, parent)
				}
				walk(r.Rules, parent)
			}
		}
	}
	walk(sheet.Rules, "")
	return p.errs
}

// lintDecls reports the declarations that the pseudo-elements sel styles do not take.
func (p *cssParser) lintDecls(decls []Decl, sel string) {
	if len(decls) == 0 || !strings.Contains(sel, ":") {
		return
	}
	var elements []string
	seen := map[string]bool{}
	for _, part := range splitSelectorList(sel) {
		if e := subjectElement(part.text); elementProps[e] != nil && !seen[e] {
			seen[e] = true
			elements = append(elements, e)
		}
	}
	for _, d := range decls {
		if strings.HasPrefix(d.Name, "--") {
			continue
		}
		name := strings.ToLower(d.Name)
		if _, known := cssProperties[name]; !known {
			continue // OUI0101
		}
		for _, e := range elements {
			if f := elementProps[e]; !f(name) {
				p.fail(d.Pos.Offset, "OUI0104", d.Name+" does not apply to ::"+e+"; it takes "+elementTakes[e])
				break
			}
		}
	}
}

// The properties that apply to a pseudo-element (CSS Pseudo-Elements 4
// sections 2 to 4, CSS Lists 3 section 3.1). Pseudo-elements not listed take
// every property.
var elementProps = map[string]func(string) bool{
	"selection":      highlightProp,
	"spelling-error": highlightProp,
	"grammar-error":  highlightProp,
	"marker":         markerProp,
	"first-line":     lineProp,
	"placeholder":    lineProp,
	"first-letter":   letterProp,
}

const (
	highlightTakes = "color, background-color, the text-decoration properties, text-shadow, fill and stroke"
	lineTakes      = "the font, color, opacity, background, text, text-decoration, animation and transition properties"
)

var elementTakes = map[string]string{
	"selection":      highlightTakes,
	"spelling-error": highlightTakes,
	"grammar-error":  highlightTakes,
	"marker":         "the font, color, white-space, direction, content, text-shadow, animation and transition properties",
	"first-line":     lineTakes,
	"placeholder":    lineTakes,
	"first-letter":   lineTakes + ", and margin, padding, border, box-shadow, initial-letter, float and clear",
}

var highlightSet = setOf("color background-color text-underline-position text-underline-offset text-shadow " +
	"fill stroke stroke-width fill-color stroke-color")

func highlightProp(n string) bool { return highlightSet[n] || hasPrefix(n, "text-decoration") }

var markerSet = setOf("color white-space white-space-collapse text-wrap text-wrap-mode text-wrap-style " +
	"text-combine-upright unicode-bidi direction content text-shadow")

func markerProp(n string) bool {
	return markerSet[n] || hasPrefix(n, "font", "animation", "transition")
}

var lineSet = setOf("color opacity word-spacing letter-spacing line-height white-space white-space-collapse text-wrap " +
	"text-wrap-mode text-wrap-style text-transform text-shadow hyphens tab-size vertical-align alignment-baseline " +
	"baseline-shift baseline-source ruby-position")

func lineProp(n string) bool {
	return lineSet[n] || hasPrefix(n, "font", "background", "text-decoration", "text-underline", "text-emphasis",
		"-webkit-text-", "animation", "transition")
}

func letterProp(n string) bool {
	return lineProp(n) || n == "box-shadow" || n == "float" || n == "clear" ||
		hasPrefix(n, "margin", "padding", "border", "initial-letter")
}

func hasPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

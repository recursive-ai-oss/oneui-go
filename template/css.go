package template

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// Sheet is a parsed component stylesheet.
type Sheet struct {
	Rules []*Rule
}

// Rule is a style rule (At empty) or an at-rule. A style rule may hold nested
// rules (CSS Nesting 1) beside its declarations; their order in the source is
// the order of the offsets of Decl.Pos and Rule.Start.
type Rule struct {
	At       string // at-rule name without '@', lower case; empty for a style rule
	Start    Pos    // first character (the '@' or the selector)
	Prelude  string // selector list or at-rule parameters, trimmed
	PreludeO int    // byte offset of the first character of Prelude
	Open     Pos    // the '{', or the zero Pos for a statement at-rule
	HasBlock bool
	Decls    []Decl
	Rules    []*Rule // rules inside a block at-rule, or nested in a style rule
}

// Decl is one declaration, "name: value".
type Decl struct {
	Name      string
	Pos       Pos
	Value     string // trimmed, without !important
	ValuePos  Pos
	Important bool
}

// supportedAt lists the at-rules a component stylesheet may use.
var supportedAt = map[string]bool{"media": true, "supports": true, "layer": true, "keyframes": true, "font-face": true,
	"container": true, "property": true, "counter-style": true}

// groupingAt are the at-rules that hold rules, and the only ones that may also
// be nested inside a style rule (CSS Nesting 1 section 3).
var groupingAt = map[string]bool{"media": true, "supports": true, "layer": true, "container": true}

// cssParser holds the state of one stylesheet parse.
type cssParser struct {
	src   string
	lines []int
	errs  []*Error
	depth int
	last  *Pos
	// frames is set inside @keyframes, whose blocks hold declarations only.
	frames bool
}

// at converts a byte offset to a position. It counts the column on from the
// last one asked for on the same line: counting from the start of the line each
// time is quadratic for a stylesheet written on one line.
func (p *cssParser) at(off int) Pos {
	if last := p.last; last != nil && last.Offset > 0 && off >= last.Offset && off <= len(p.src) && strings.IndexByte(p.src[last.Offset:off], '\n') < 0 {
		*last = Pos{Offset: off, Line: last.Line, Col: last.Col + utf8.RuneCountInString(p.src[last.Offset:off])}
		return *last
	}
	pos := PosAt(p.src, p.lines, off)
	if p.last == nil {
		p.last = new(Pos)
	}
	*p.last = pos
	return pos
}
func (p *cssParser) fail(off int, id, msg string) {
	pos := p.at(off)
	p.errs = append(p.errs, &Error{ID: id, Line: pos.Line, Col: pos.Col, Offset: pos.Offset, Msg: msg})
}

// ParseCSS parses a component stylesheet. It reports OUI0100 for syntax
// errors, OUI0103 for constructs a component stylesheet cannot hold (@import,
// unsupported at-rules, unknown pseudo-classes), OUI0105 for a container query
// the renderer does not evaluate and OUI0106 for an @property or
// @counter-style rule it would drop. It keeps going after an error, so one call
// lists every problem it can find. Property names and values are checked
// separately by CheckDecl and CheckValue, and the stricter rules of this
// version by Lint.
func ParseCSS(src string) (*Sheet, error) {
	p := &cssParser{src: src, lines: lineStarts(src)}
	if len(src) > MaxSource {
		return &Sheet{}, ErrorList{{ID: "OUI0100", Line: 1, Col: 1, Msg: "stylesheet is too large"}}
	}
	sh := &Sheet{}
	p.parseRules(0, &sh.Rules, false)
	if len(p.errs) == 0 {
		p.checkExpansion(sh.Rules)
	}
	sort.SliceStable(p.errs, func(i, j int) bool { return p.errs[i].Offset < p.errs[j].Offset })
	if len(p.errs) > 0 {
		return sh, ErrorList(p.errs)
	}
	return sh, nil
}

// skipSpace skips whitespace and comments.
func (p *cssParser) skipSpace(i int) int {
	s := p.src
	for i < len(s) {
		switch {
		case isSpace(s[i]):
			i++
		case strings.HasPrefix(s[i:], "/*"):
			e := strings.Index(s[i+2:], "*/")
			if e < 0 {
				return len(s)
			}
			i += 2 + e + 2
		case strings.HasPrefix(s[i:], "<!--") || strings.HasPrefix(s[i:], "-->"):
			i += 3
			if s[i-3] == '<' {
				i++
			}
		default:
			return i
		}
	}
	return i
}

// scanTo returns the offset of the first of stops at nesting depth zero,
// reading strings, comments, parentheses and brackets; len(src) when none.
func (p *cssParser) scanTo(i int, stops string) int {
	s := p.src
	depth := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\':
			i += 2
			continue
		case c == '"' || c == '\'':
			i++
			for i < len(s) && s[i] != c && s[i] != '\n' {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			e := strings.Index(s[i+2:], "*/")
			if e < 0 {
				return len(s)
			}
			i += 2 + e + 1
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth > 0 {
				depth--
			}
		case depth == 0 && strings.IndexByte(stops, c) >= 0:
			return i
		}
		i++
	}
	return len(s)
}

// matchBlock returns the offset of the '}' closing the '{' at open, or -1.
func (p *cssParser) matchBlock(open int) int {
	s := p.src
	depth := 0
	i := open
	for i < len(s) {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		case '"', '\'':
			q := s[i]
			i++
			for i < len(s) && s[i] != q && s[i] != '\n' {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				e := strings.Index(s[i+2:], "*/")
				if e < 0 {
					return -1
				}
				i += 2 + e + 1
			}
		case '\\':
			i++
		}
		i++
	}
	return -1
}

// parseRules parses rules from i until a '}' (when inBlock) or the end, and
// returns the offset after what it consumed.
func (p *cssParser) parseRules(i int, out *[]*Rule, inBlock bool) int {
	s := p.src
	if p.depth > MaxDepth {
		p.fail(i, "OUI0100", "rules are nested too deeply")
		return len(s)
	}
	p.depth++
	defer func() { p.depth-- }()
	for {
		i = p.skipSpace(i)
		if i >= len(s) {
			return i
		}
		if s[i] == '}' {
			if inBlock {
				return i
			}
			p.fail(i, "OUI0100", "unexpected '}'")
			i++
			continue
		}
		start := i
		isAt := s[i] == '@'
		stop := p.scanTo(i, "{;}")
		stmtEnd := stop >= len(s) || s[stop] == '}' || s[stop] == ';'
		if stmtEnd && !isAt {
			p.fail(start, "OUI0100", "expected '{' after the selector")
			switch {
			case stop >= len(s):
				i = stop
			case s[stop] == '}' && inBlock:
				i = stop // the caller closes the block
			default:
				i = stop + 1
			}
			continue
		}
		r := p.newRule(start, stop, isAt)
		if stmtEnd {
			if stop < len(s) && s[stop] == ';' {
				i = stop + 1
			} else {
				i = stop
			}
			if isAt && (r.At == "container" || r.At == "property" || r.At == "counter-style") {
				p.fail(start, "OUI0100", "expected '{' after @"+r.At)
			}
			*out = append(*out, r)
			continue
		}
		// a block
		r.HasBlock = true
		r.Open = p.at(stop)
		closeAt := p.matchBlock(stop)
		if closeAt < 0 {
			p.fail(stop, "OUI0100", "unclosed '{'")
			closeAt = len(s)
		}
		switch {
		case isAt && !supportedAt[r.At]:
			// skipped
		case isAt && (groupingAt[r.At] || r.At == "keyframes"):
			if r.At == "container" {
				p.checkContainer(r)
			}
			// the body holds rules; parse it in place with a bound
			if p.last == nil {
				p.last = new(Pos)
			}
			sub := &cssParser{src: s[:closeAt], lines: p.lines, depth: p.depth, frames: r.At == "keyframes", last: p.last}
			sub.parseRules(stop+1, &r.Rules, false)
			p.errs = append(p.errs, sub.errs...)
		case isAt: // font-face, property, counter-style: descriptors
			p.parseBody(stop+1, closeAt, r, false)
			p.checkDescriptorRule(r)
		default:
			p.checkSelector(r.PreludeO, r.Prelude)
			p.parseBody(stop+1, closeAt, r, !p.frames)
		}
		*out = append(*out, r)
		if closeAt >= len(s) {
			return len(s)
		}
		i = closeAt + 1
	}
}

// newRule reads the prelude src[start:stop] of a style rule or an at-rule.
func (p *cssParser) newRule(start, stop int, isAt bool) *Rule {
	prelude := strings.TrimSpace(p.src[start:stop])
	r := &Rule{Start: p.at(start), Prelude: prelude, PreludeO: start}
	if isAt {
		name := atName(prelude)
		rest := prelude[1+len(name):]
		r.At = strings.ToLower(name)
		r.Prelude = strings.TrimSpace(rest)
		r.PreludeO = start + 1 + len(name) + (len(rest) - len(strings.TrimLeft(rest, " \t\r\n\f")))
		if !supportedAt[r.At] {
			p.fail(start, "OUI0103", unsupportedAt(r.At, name))
		}
	}
	return r
}

func unsupportedAt(at, name string) string {
	switch at {
	case "scope":
		return "@scope is not supported: the renderer reads it and never applies it; use nested rules"
	case "starting-style":
		return "@starting-style is not supported: the renderer does not start transitions from it"
	}
	return "@" + name + " is not supported in a component stylesheet; move it to the app's global styles"
}

func atName(prelude string) string {
	j := 1
	for j < len(prelude) && (prelude[j] == '-' || prelude[j] >= 'a' && prelude[j] <= 'z' || prelude[j] >= 'A' && prelude[j] <= 'Z' || prelude[j] >= '0' && prelude[j] <= '9') {
		j++
	}
	return prelude[1:j]
}

// parseDecls parses the declarations in src[from:to].
func (p *cssParser) parseDecls(from, to int, r *Rule) { p.parseBody(from, to, r, false) }

// parseBody parses the block src[from:to] of r: declarations and, when nest is
// set, nested style rules and grouping at-rules (CSS Nesting 1).
func (p *cssParser) parseBody(from, to int, r *Rule, nest bool) {
	s := p.src[:to]
	sub := &cssParser{src: s, lines: p.lines}
	i := from
	for {
		i = sub.skipSpace(i)
		if i >= len(s) {
			break
		}
		if s[i] == ';' {
			i++
			continue
		}
		start := i
		stop := sub.scanTo(i, ";{")
		custom := strings.HasPrefix(s[start:], "--")
		if stop < len(s) && s[stop] == '{' && custom {
			// A custom property may hold a block (CSS Variables 1 section 2).
			if e := sub.matchBlock(stop); e >= 0 {
				stop = sub.scanTo(e+1, ";")
			}
		}
		if stop < len(s) && s[stop] == '{' || nest && s[start] == '@' {
			i = p.parseNested(start, stop, to, r, nest)
			continue
		}
		colon := sub.scanTo(start, ":;")
		if colon >= stop || colon >= len(s) || s[colon] != ':' {
			p.fail(start, "OUI0100", "expected ':' in the declaration")
			i = stop + 1
			continue
		}
		name := strings.TrimSpace(s[start:colon])
		v := colon + 1
		for v < stop && isSpace(s[v]) {
			v++
		}
		value := strings.TrimSpace(s[v:stop])
		d := Decl{Name: name, Pos: p.at(start), ValuePos: p.at(v)}
		if k := strings.LastIndex(value, "!"); k >= 0 && strings.EqualFold(strings.TrimSpace(value[k+1:]), "important") {
			d.Important = true
			value = strings.TrimSpace(value[:k])
		}
		d.Value = value
		if name == "" {
			p.fail(start, "OUI0100", "a declaration has no property name")
		} else {
			r.Decls = append(r.Decls, d)
		}
		i = stop + 1
	}
}

// parseNested parses a rule inside the block of r that starts at start and whose
// prelude ends at stop, and returns the offset after it.
func (p *cssParser) parseNested(start, stop, to int, r *Rule, nest bool) int {
	s := p.src[:to]
	block := stop < len(s) && s[stop] == '{'
	end := stop + 1
	if block {
		e := (&cssParser{src: s}).matchBlock(stop)
		if e < 0 {
			e = len(s)
		}
		end = e + 1
	}
	if !nest {
		p.fail(start, "OUI0103", "nested rules are not supported here; write each rule on its own")
		return end
	}
	if p.depth >= MaxDepth {
		p.fail(start, "OUI0100", "rules are nested too deeply")
		return len(s)
	}
	isAt := s[start] == '@'
	n := p.newRule(start, stop, isAt)
	if !block || isAt && !groupingAt[n.At] {
		if isAt && supportedAt[n.At] {
			p.fail(start, "OUI0103", "@"+n.At+" cannot be nested in a style rule")
		}
		return end
	}
	n.HasBlock = true
	n.Open = p.at(stop)
	if n.At == "container" {
		p.checkContainer(n)
	}
	if !isAt {
		p.checkSelector(n.PreludeO, n.Prelude)
	}
	p.depth++
	p.parseBody(stop+1, end-1, n, true)
	p.depth--
	r.Rules = append(r.Rules, n)
	return end
}

// ---- property and value checks ------------------------------------------------------------

// globalKeywords are accepted as the value of every property (CSS Cascade 4).
var globalKeywords = setOf("inherit initial unset revert revert-layer")

type kwSpec struct {
	kw    map[string]bool
	other bool // also accepts numbers, dimensions, percentages, strings and functions
}

func kws(other bool, s string) kwSpec { return kwSpec{setOf(s), other} }

var breakValues = "auto avoid always all avoid-page page left right recto verso avoid-column column avoid-region region"

// keywordProps are the properties whose value the build checks. The others
// are checked for balance and emptiness only.
var keywordProps = map[string]kwSpec{
	"animation-duration":   kws(true, "auto"),
	"aspect-ratio":         kws(true, "auto"),
	"backface-visibility":  kws(false, "visible hidden"),
	"border-collapse":      kws(false, "separate collapse"),
	"border-image-repeat":  kws(false, "stretch repeat round space"),
	"border-image-slice":   kws(true, "fill"),
	"border-image-width":   kws(true, "auto"),
	"box-decoration-break": kws(false, "slice clone"),
	"box-sizing":           kws(false, "content-box border-box"),
	"break-after":          kws(false, breakValues),
	"break-before":         kws(false, breakValues),
	"break-inside":         kws(false, "auto avoid avoid-page avoid-column avoid-region"),
	"caption-side":         kws(false, "top bottom"),
	"clear":                kws(false, "inline-start inline-end block-start block-end left right top bottom both-inline both-block both none"),
	"clip-rule":            kws(false, "nonzero evenodd"),
	"column-count":         kws(true, "auto"),
	"column-fill":          kws(false, "auto balance balance-all"),
	"column-span":          kws(false, "none all"),
	"contain":              kws(false, "none strict content size layout style paint inline-size"),
	"direction":            kws(false, "ltr rtl"),
	"empty-cells":          kws(false, "show hide"),
	"fill-rule":            kws(false, "nonzero evenodd"),
	"flex-direction":       kws(false, "row row-reverse column column-reverse"),
	"flex-wrap":            kws(false, "nowrap wrap wrap-reverse"),
	"font-stretch":         kws(true, "normal condensed expanded ultra-condensed extra-condensed semi-condensed semi-expanded extra-expanded ultra-expanded"),
	"font-style":           kws(true, "normal italic oblique"),
	// CSS Fonts 4 section 6.7: normal, or any of figure, spacing and fraction keywords with ordinal and slashed-zero.
	"font-variant-numeric":    kws(false, "normal lining-nums oldstyle-nums proportional-nums tabular-nums diagonal-fractions stacked-fractions ordinal slashed-zero"),
	"grid-auto-flow":          kws(false, "row column dense"),
	"hyphens":                 kws(false, "none manual auto"),
	"image-orientation":       kws(true, "from-image none flip"),
	"image-rendering":         kws(false, "auto smooth high-quality pixelated crisp-edges"),
	"letter-spacing":          kws(true, "normal"),
	"line-break":              kws(false, "auto loose normal strict anywhere"),
	"line-height":             kws(true, "normal"),
	"list-style-position":     kws(false, "inside outside"),
	"object-fit":              kws(false, "fill contain cover none scale-down"),
	"overflow-wrap":           kws(false, "normal break-word anywhere"),
	"overflow-x":              kws(false, "visible hidden clip scroll auto"),
	"overflow-y":              kws(false, "visible hidden clip scroll auto"),
	"paint-order":             kws(false, "normal fill stroke markers"),
	"perspective":             kws(true, "none"),
	"rotate":                  kws(true, "none x y z"),
	"scale":                   kws(true, "none"),
	"scrollbar-gutter":        kws(false, "auto stable both-edges"),
	"scrollbar-width":         kws(false, "auto thin none"),
	"stroke-dasharray":        kws(true, "none"),
	"stroke-linecap":          kws(false, "butt round square"),
	"stroke-linejoin":         kws(false, "miter round bevel miter-clip arcs"),
	"table-layout":            kws(false, "auto fixed"),
	"text-align-last":         kws(false, "auto start end left right center justify match-parent"),
	"text-anchor":             kws(false, "start middle end"),
	"text-decoration-line":    kws(false, "none underline overline line-through blink spelling-error grammar-error"),
	"text-decoration-style":   kws(false, "solid double dotted dashed wavy"),
	"text-indent":             kws(true, "hanging each-line"),
	"text-justify":            kws(false, "auto none inter-word inter-character distribute"),
	"text-transform":          kws(false, "none capitalize uppercase lowercase full-width full-size-kana math-auto"),
	"text-underline-offset":   kws(true, "auto"),
	"text-underline-position": kws(false, "auto from-font under left right"),
	"text-wrap-mode":          kws(false, "wrap nowrap"),
	// Pointer Events, the touch-action property.
	"touch-action":         kws(false, "auto none pan-x pan-left pan-right pan-y pan-up pan-down pinch-zoom manipulation"),
	"transform-box":        kws(false, "content-box border-box fill-box stroke-box view-box"),
	"transform-origin":     kws(true, "center left right top bottom"),
	"transform-style":      kws(false, "flat preserve-3d"),
	"translate":            kws(true, "none"),
	"unicode-bidi":         kws(false, "normal embed isolate bidi-override isolate-override plaintext"),
	"vector-effect":        kws(false, "none non-scaling-stroke non-scaling-size non-rotation fixed-position"),
	"visibility":           kws(false, "visible hidden force-hidden collapse"),
	"white-space-collapse": kws(false, "collapse discard preserve preserve-breaks preserve-spaces break-spaces"),
	"word-break":           kws(false, "normal break-all keep-all manual auto-phrase break-word"),
	"word-spacing":         kws(true, "normal"),
	"writing-mode":         kws(false, "horizontal-tb vertical-rl vertical-lr sideways-rl sideways-lr"),
	"z-index":              kws(true, "auto"),
}

// Closest returns the supported property nearest in spelling to name, or "".
func Closest(name string) string {
	best, bd := "", 1<<30
	for p := range cssProperties {
		if d := editDistance(name, p); d < bd || (d == bd && p < best) {
			best, bd = p, d
		}
	}
	if bd <= 3 || bd <= len(name)/3 {
		return best
	}
	return ""
}

func editDistance(a, b string) int {
	if len(a) > 64 || len(b) > 64 {
		return 1 << 20
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// CheckDecl checks one property and its value against the table of what the
// renderer draws (see the package comment of oneui/gen). It returns "" when
// the declaration is fine, "OUI0101" for an unknown property and "OUI0102"
// for a value the property cannot take, with a message.
//
// Custom properties (--name) always pass. Values that use var() or env()
// are not checked.
func CheckDecl(name, value string) (id, msg string) {
	if strings.HasPrefix(name, "--") {
		return "", ""
	}
	lname := strings.ToLower(name)
	if _, ok := cssProperties[lname]; !ok {
		m := "unknown CSS property " + name
		if c := Closest(lname); c != "" {
			m += "; did you mean " + c + "?"
		}
		return "OUI0101", m
	}
	if strings.TrimSpace(value) == "" {
		return "OUI0102", "the value of " + name + " is empty"
	}
	if !balanced(value) {
		return "OUI0102", "the value of " + name + " has unbalanced parentheses or quotes"
	}
	lv := strings.ToLower(value)
	if strings.Contains(lv, "var(") || strings.Contains(lv, "env(") {
		return "", ""
	}
	spec, ok := keywordProps[lname]
	if !ok {
		return "", ""
	}
	for _, tok := range valueTokens(lv) {
		if globalKeywords[tok] || spec.kw[tok] {
			continue
		}
		c := tok[0]
		isIdent := c == '-' && len(tok) > 1 && (tok[1] >= 'a' && tok[1] <= 'z') || c >= 'a' && c <= 'z' || c == '_'
		if strings.ContainsAny(tok, "(") {
			isIdent = false // a function: calc(), clamp(), ...
			if spec.other {
				continue
			}
		}
		if !isIdent && spec.other {
			continue
		}
		keys := make([]string, 0, len(spec.kw))
		for k := range spec.kw {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return "OUI0102", "\"" + tok + "\" is not a value of " + name + "; use one of: " + strings.Join(keys, ", ")
	}
	return "", ""
}

func balanced(v string) bool {
	depth := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		case '"', '\'':
			q := v[i]
			i++
			for i < len(v) && v[i] != q {
				if v[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(v) {
				return false
			}
		}
	}
	return depth == 0
}

// valueTokens splits a value at top-level whitespace, commas and slashes.
func valueTokens(v string) []string {
	var out []string
	depth := 0
	start := -1
	for i := 0; i <= len(v); i++ {
		var c byte = ' '
		if i < len(v) {
			c = v[i]
		}
		sep := depth == 0 && (isSpace(c) || c == ',' || c == '/')
		if c == '(' {
			depth++
		} else if c == ')' && depth > 0 {
			depth--
		}
		if sep {
			if start >= 0 {
				out = append(out, v[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

// ParseInline parses the declarations of a style="..." attribute value.
// Offsets of the returned declarations are relative to the start of v: the
// caller adds the position of the attribute value.
func ParseInline(v string) ([]Decl, error) {
	p := &cssParser{src: v, lines: lineStarts(v)}
	r := &Rule{}
	p.parseDecls(0, len(v), r)
	if len(p.errs) > 0 {
		return r.Decls, ErrorList(p.errs)
	}
	return r.Decls, nil
}

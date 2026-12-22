package template

import (
	"sort"
	"strings"
)

// Sheet is a parsed component stylesheet.
type Sheet struct {
	Rules []*Rule
}

// Rule is a style rule (At empty) or an at-rule.
type Rule struct {
	At       string // at-rule name without '@', lower case; empty for a style rule
	Start    Pos    // first character (the '@' or the selector)
	Prelude  string // selector list or at-rule parameters, trimmed
	PreludeO int    // byte offset of the first character of Prelude
	Open     Pos    // the '{', or the zero Pos for a statement at-rule
	HasBlock bool
	Decls    []Decl
	Rules    []*Rule // rules inside @media, @supports, @layer, @keyframes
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
var supportedAt = map[string]bool{"media": true, "supports": true, "layer": true, "keyframes": true, "font-face": true}

// cssParser holds the state of one stylesheet parse.
type cssParser struct {
	src   string
	lines []int
	errs  []*Error
	depth int
}

func (p *cssParser) at(off int) Pos { return PosAt(p.src, p.lines, off) }
func (p *cssParser) fail(off int, id, msg string) {
	pos := p.at(off)
	p.errs = append(p.errs, &Error{ID: id, Line: pos.Line, Col: pos.Col, Offset: pos.Offset, Msg: msg})
}

// ParseCSS parses a component stylesheet. It reports OUI0100 for syntax
// errors and OUI0103 for constructs a component stylesheet cannot hold
// (@import, nested rules, unsupported at-rules, unknown pseudo-classes). It
// keeps going after an error, so one call lists every problem it can find.
// Property names and values are checked separately by CheckDecl.
func ParseCSS(src string) (*Sheet, error) {
	p := &cssParser{src: src, lines: lineStarts(src)}
	if len(src) > MaxSource {
		return &Sheet{}, ErrorList{{ID: "OUI0100", Line: 1, Col: 1, Msg: "stylesheet is too large"}}
	}
	sh := &Sheet{}
	end := p.parseRules(0, &sh.Rules, false)
	_ = end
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
		prelude := strings.TrimSpace(s[start:stop])
		r := &Rule{Start: p.at(start), Prelude: prelude, PreludeO: start}
		if isAt {
			name := atName(prelude)
			r.At = strings.ToLower(name)
			r.Prelude = strings.TrimSpace(prelude[1+len(name):])
			r.PreludeO = start + 1 + len(name) + (len(prelude[1+len(name):]) - len(strings.TrimLeft(prelude[1+len(name):], " \t\r\n")))
			if !supportedAt[r.At] {
				p.fail(start, "OUI0103", "@"+name+" is not supported in a component stylesheet; move it to the app's global styles")
			}
		}
		if stmtEnd {
			if stop < len(s) && s[stop] == ';' {
				i = stop + 1
			} else {
				i = stop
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
		case isAt && (r.At == "media" || r.At == "supports" || r.At == "layer"):
			// the body holds rules; parse it in place with a bound
			sub := &cssParser{src: s[:closeAt], lines: p.lines, depth: p.depth}
			sub.parseRules(stop+1, &r.Rules, false)
			p.errs = append(p.errs, sub.errs...)
		case isAt && r.At == "keyframes":
			sub := &cssParser{src: s[:closeAt], lines: p.lines, depth: p.depth}
			sub.parseRules(stop+1, &r.Rules, false)
			p.errs = append(p.errs, sub.errs...)
		case isAt: // font-face
			p.parseDecls(stop+1, closeAt, r)
		default:
			p.checkSelector(r.PreludeO, r.Prelude)
			p.parseDecls(stop+1, closeAt, r)
		}
		*out = append(*out, r)
		if closeAt >= len(s) {
			return len(s)
		}
		i = closeAt + 1
	}
}

func atName(prelude string) string {
	j := 1
	for j < len(prelude) && (prelude[j] == '-' || prelude[j] >= 'a' && prelude[j] <= 'z' || prelude[j] >= 'A' && prelude[j] <= 'Z' || prelude[j] >= '0' && prelude[j] <= '9') {
		j++
	}
	return prelude[1:j]
}

// parseDecls parses the declarations in src[from:to].
func (p *cssParser) parseDecls(from, to int, r *Rule) {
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
		if stop < len(s) && s[stop] == '{' {
			p.fail(start, "OUI0103", "nested rules are not supported in a component stylesheet; write each rule on its own")
			if e := sub.matchBlock(stop); e >= 0 {
				i = e + 1
			} else {
				i = len(s)
			}
			continue
		}
		text := s[start:stop]
		colon := sub.scanTo(start, ":;")
		if colon >= stop || colon >= len(s) || s[colon] != ':' {
			p.fail(start, "OUI0100", "expected ':' in the declaration")
			i = stop + 1
			continue
		}
		_ = text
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

// pseudoClasses and pseudoElements are the ones a component stylesheet may
// use (Selectors Level 4).
var pseudoClasses = setOf("hover focus active disabled enabled checked first-child last-child only-child first-of-type last-of-type only-of-type nth-child nth-last-child nth-of-type nth-last-of-type not is where has root empty focus-within focus-visible link visited any-link placeholder-shown read-only read-write required optional indeterminate target lang dir default valid invalid in-range out-of-range scope global host defined")
var pseudoElements = setOf("before after first-line first-letter placeholder selection marker backdrop file-selector-button")

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// checkSelector reports unknown pseudo-classes and pseudo-elements in a
// selector list that starts at byte offset base.
func (p *cssParser) checkSelector(base int, sel string) {
	for i := 0; i < len(sel); i++ {
		switch sel[i] {
		case '"', '\'':
			q := sel[i]
			i++
			for i < len(sel) && sel[i] != q {
				if sel[i] == '\\' {
					i++
				}
				i++
			}
		case '\\':
			i++
		case '[':
			for i < len(sel) && sel[i] != ']' {
				if sel[i] == '"' || sel[i] == '\'' {
					q := sel[i]
					i++
					for i < len(sel) && sel[i] != q {
						i++
					}
				}
				i++
			}
		case ':':
			j := i + 1
			el := false
			if j < len(sel) && sel[j] == ':' {
				el = true
				j++
			}
			k := j
			for k < len(sel) && (sel[k] == '-' || sel[k] >= 'a' && sel[k] <= 'z' || sel[k] >= 'A' && sel[k] <= 'Z' || sel[k] >= '0' && sel[k] <= '9' || sel[k] == '_') {
				k++
			}
			name := strings.ToLower(sel[j:k])
			ok := pseudoClasses[name]
			if el {
				ok = pseudoElements[name]
			} else if pseudoElements[name] && (name == "before" || name == "after" || name == "first-line" || name == "first-letter") {
				ok = true // the one-colon spelling CSS 2 allows
			}
			if !ok {
				p.fail(base+i, "OUI0103", "unsupported pseudo-"+map[bool]string{true: "element", false: "class"}[el]+" :"+name+" in a component stylesheet")
			}
			i = k - 1
		}
	}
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
	// CSS UI 4 section 5.1; hand is the legacy alias of pointer.
	"cursor":         kws(true, "auto default none context-menu help pointer hand progress wait cell crosshair text vertical-text alias copy move no-drop not-allowed grab grabbing all-scroll col-resize row-resize n-resize e-resize s-resize w-resize ne-resize nw-resize se-resize sw-resize ew-resize ns-resize nesw-resize nwse-resize zoom-in zoom-out"),
	"direction":      kws(false, "ltr rtl"),
	"empty-cells":    kws(false, "show hide"),
	"fill-rule":      kws(false, "nonzero evenodd"),
	"flex-direction": kws(false, "row row-reverse column column-reverse"),
	"flex-wrap":      kws(false, "nowrap wrap wrap-reverse"),
	"font-stretch":   kws(true, "normal condensed expanded ultra-condensed extra-condensed semi-condensed semi-expanded extra-expanded ultra-expanded"),
	"font-style":     kws(true, "normal italic oblique"),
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
		// A vendor keyword (cursor: -webkit-grab) is written as a fallback beside the standard one.
		if globalKeywords[tok] || spec.kw[tok] || lname == "cursor" && strings.HasPrefix(tok, "-") {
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

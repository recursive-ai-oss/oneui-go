package dom

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Selector is a compiled selector list (Selectors Level 4). Compile one with
// [Compile] or let [Document.Query] and [Document.QueryAll] cache it.
//
// Supported: type, universal, #id, .class, attribute selectors ([a], [a=v],
// ~= |= ^= $= *=, quoted or bare values, the i and s flags), the descendant,
// child (>), next-sibling (+) and later-sibling (~) combinators, selector
// lists, and the pseudo-classes :first-child :last-child :only-child
// :first-of-type :last-of-type :only-of-type :nth-child() :nth-last-child()
// :nth-of-type() :nth-last-of-type() :empty :checked :disabled :enabled :focus
// :not() :is() and :where(). The pseudo-elements ::before, ::after,
// ::first-line, ::first-letter, ::marker, ::placeholder, ::selection and
// ::backdrop are valid at the top level of a selector and match no element, as
// in a browser's querySelectorAll (Selectors Level 4 section 3.6). Anything
// else is a syntax error.
//
// An attribute selector still open at the end of the input is closed there
// (CSS Syntax Level 3 section 5.4.8), so "[a" means "[a]". An unquoted
// attribute value must be an identifier (Selectors Level 4 section 6.1), so
// "[n=1]" is an error and "[n='1']" is not.
//
// Type selectors match HTML elements case-insensitively and SVG elements
// case-sensitively, as in a browser's document.
type Selector struct {
	src  string
	list []complexSel
}

type complexSel struct {
	parts []compound
	combs []byte // combs[i] joins parts[i-1] and parts[i]; combs[0] is unused
}

type compound []simple

type simple struct {
	kind uint8
	name string
	op   string
	val  string
	ci   bool
	a, b int
	list []complexSel
}

const (
	sType uint8 = iota
	sAny
	sID
	sClass
	sAttr
	sFirstChild
	sLastChild
	sOnlyChild
	sFirstType
	sLastType
	sOnlyType
	sNth
	sNthLast
	sNthType
	sNthLastType
	sEmpty
	sChecked
	sDisabled
	sEnabled
	sFocus
	sModal
	sPopoverOpen
	sNot
	sIs
	sPseudoElement
)

// SelectorError is a selector syntax error. It wraps [ErrSelector].
type SelectorError struct {
	Selector string
	Offset   int // byte offset of the problem in Selector
	Msg      string
}

// Error implements error.
func (e *SelectorError) Error() string {
	return fmt.Sprintf("dom: invalid selector %q at byte %d: %s", e.Selector, e.Offset, e.Msg)
}

// Unwrap returns [ErrSelector].
func (e *SelectorError) Unwrap() error { return ErrSelector }

// Limits on a selector, so a hostile one cannot exhaust the parser.
const (
	maxSelectorLen   = 1 << 16
	maxSelectorDepth = 16
	maxCompounds     = 64
)

// String returns the source text.
func (s *Selector) String() string { return s.src }

type selParser struct {
	src   string
	depth int
}

func (p *selParser) err(pos int, format string, a ...any) error {
	return &SelectorError{Selector: p.src, Offset: pos, Msg: fmt.Sprintf(format, a...)}
}

// Compile parses a selector list. The error is a *[SelectorError].
func Compile(selector string) (*Selector, error) {
	if len(selector) > maxSelectorLen {
		return nil, &SelectorError{Selector: selector[:32] + "...", Offset: 0, Msg: "selector too long"}
	}
	p := &selParser{src: selector}
	list, end, err := p.list(0, false)
	if err != nil {
		return nil, err
	}
	if end != len(selector) {
		return nil, p.err(end, "unexpected character")
	}
	return &Selector{src: selector, list: list}, nil
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

func (p *selParser) skip(i int) int {
	for i < len(p.src) && isSpace(p.src[i]) {
		i++
	}
	return i
}

// list parses comma-separated complex selectors from i. Inside parentheses it
// stops at the closing ')' (not consumed); at top level it must reach the end.
func (p *selParser) list(i int, nested bool) ([]complexSel, int, error) {
	var out []complexSel
	for {
		i = p.skip(i)
		var cs complexSel
		comb := byte(' ')
		for {
			c, next, err := p.compound(i)
			if err != nil {
				return nil, 0, err
			}
			if len(cs.parts) >= maxCompounds {
				return nil, 0, p.err(i, "selector has too many compound selectors")
			}
			cs.parts = append(cs.parts, c)
			cs.combs = append(cs.combs, comb)
			i = next
			j := p.skip(i)
			if j >= len(p.src) || p.src[j] == ',' || (nested && p.src[j] == ')') {
				i = j
				break
			}
			switch p.src[j] {
			case '>', '+', '~':
				comb = p.src[j]
				j = p.skip(j + 1)
				if j >= len(p.src) || p.src[j] == ',' || (nested && p.src[j] == ')') {
					return nil, 0, p.err(j, "selector expected after combinator")
				}
				i = j
			default:
				if j == i {
					return nil, 0, p.err(i, "unexpected character %q", p.src[i])
				}
				comb = ' '
				i = j
			}
		}
		out = append(out, cs)
		if i >= len(p.src) || p.src[i] != ',' {
			return out, i, nil
		}
		i++
	}
}

func identStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b >= 0x80 || b == '\\'
}

func identChar(b byte) bool { return identStart(b) || b == '-' || (b >= '0' && b <= '9') }

// ident reads a CSS identifier at i (with backslash escapes) and returns it
// unescaped, or ok false.
func (p *selParser) ident(i int) (string, int, bool) {
	s := p.src
	j := i
	if j < len(s) && s[j] == '-' {
		j++
		if j < len(s) && s[j] == '-' { // "--x"
			j++
		}
	}
	if j >= len(s) || !identStart(s[j]) {
		return "", i, false
	}
	var sb strings.Builder
	sb.WriteString(s[i:j])
	for j < len(s) && identChar(s[j]) {
		if s[j] == '\\' {
			if j+1 >= len(s) {
				return "", i, false
			}
			r, n := utf8.DecodeRuneInString(s[j+1:])
			sb.WriteRune(r)
			j += 1 + n
			continue
		}
		sb.WriteByte(s[j])
		j++
	}
	return sb.String(), j, true
}

func (p *selParser) compound(i int) (compound, int, error) {
	start := i
	var c compound
	s := p.src
	if i < len(s) && s[i] == '*' {
		c = append(c, simple{kind: sAny})
		i++
	} else if name, j, ok := p.ident(i); ok {
		c = append(c, simple{kind: sType, name: name})
		i = j
	}
	pe := false
loop:
	for i < len(s) {
		if pe && (s[i] == '#' || s[i] == '.' || s[i] == '[') {
			// Selectors 4 section 3.6: only user-action and similar pseudo-classes
			// may follow a pseudo-element.
			return nil, 0, p.err(i, "nothing but a pseudo-class may follow a pseudo-element")
		}
		switch s[i] {
		case '#', '.':
			name, j, ok := p.ident(i + 1)
			if !ok {
				return nil, 0, p.err(i, "identifier expected")
			}
			k := sID
			if s[i] == '.' {
				k = sClass
			}
			c = append(c, simple{kind: k, name: name})
			i = j
		case '[':
			a, j, err := p.attr(i)
			if err != nil {
				return nil, 0, err
			}
			c = append(c, a)
			i = j
		case ':':
			ps, j, err := p.pseudo(i)
			if err != nil {
				return nil, 0, err
			}
			if pe && ps.kind == sPseudoElement {
				return nil, 0, p.err(i, "only one pseudo-element is allowed")
			}
			pe = pe || ps.kind == sPseudoElement
			c = append(c, ps)
			i = j
		default:
			break loop
		}
	}
	if i == start {
		return nil, 0, p.err(i, "selector expected")
	}
	return c, i, nil
}

func (p *selParser) attr(i int) (simple, int, error) {
	s := p.src
	open := i
	i = p.skip(i + 1)
	name, j, ok := p.ident(i)
	if !ok {
		return simple{}, 0, p.err(i, "attribute name expected")
	}
	a := simple{kind: sAttr, name: name}
	i = p.skip(j)
	if i >= len(s) {
		return a, i, nil // closed at the end of the input
	}
	if s[i] == ']' {
		return a, i + 1, nil
	}
	op := ""
	switch {
	case s[i] == '=':
		op = "="
	case i+1 < len(s) && s[i+1] == '=' && strings.IndexByte("~|^$*", s[i]) >= 0:
		op = s[i : i+2]
	default:
		return simple{}, 0, p.err(i, "attribute operator or ] expected")
	}
	a.op = op
	i = p.skip(i + len(op))
	if i >= len(s) {
		return simple{}, 0, p.err(open, "unclosed attribute selector")
	}
	if q := s[i]; q == '"' || q == '\'' {
		var sb strings.Builder
		i++
		for {
			if i >= len(s) {
				break // CSS Syntax 3 section 4.3.5: a string ends at the end of the input
			}
			if s[i] == q {
				i++
				break
			}
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			sb.WriteByte(s[i])
			i++
		}
		a.val = sb.String()
	} else {
		v, j, ok := p.ident(i)
		if !ok {
			return simple{}, 0, p.err(i, "attribute value must be an identifier or a string")
		}
		a.val = v
		i = j
	}
	i = p.skip(i)
	if i < len(s) && (s[i] == 'i' || s[i] == 'I' || s[i] == 's' || s[i] == 'S') {
		a.ci = s[i] == 'i' || s[i] == 'I'
		i = p.skip(i + 1)
	}
	if i >= len(s) {
		return a, i, nil // closed at the end of the input
	}
	if s[i] != ']' {
		return simple{}, 0, p.err(i, "] expected")
	}
	return a, i + 1, nil
}

func (p *selParser) pseudo(i int) (simple, int, error) {
	s := p.src
	at := i
	if strings.HasPrefix(s[i:], "::") {
		name, j, ok := p.ident(i + 2)
		if !ok || !pseudoElements[strings.ToLower(name)] {
			return simple{}, 0, p.err(i, "unknown pseudo-element")
		}
		if p.depth > 0 {
			return simple{}, 0, p.err(i, "a pseudo-element is not allowed inside :not(), :is() or :where()")
		}
		return simple{kind: sPseudoElement}, j, nil
	}
	name, j, ok := p.ident(i + 1)
	if !ok {
		return simple{}, 0, p.err(i, "pseudo-class name expected")
	}
	name = strings.ToLower(name)
	if j < len(s) && s[j] == '(' {
		closeAt, err := p.matchParen(j)
		if err != nil {
			return simple{}, 0, err
		}
		arg := s[j+1 : closeAt]
		next := closeAt + 1
		switch name {
		case "not", "is", "where":
			if p.depth >= maxSelectorDepth {
				return simple{}, 0, p.err(j, "selectors nested too deeply")
			}
			sub := &selParser{src: s, depth: p.depth + 1}
			list, end, err := sub.list(j+1, true)
			if err != nil {
				return simple{}, 0, err
			}
			if end != closeAt {
				return simple{}, 0, p.err(end, "unexpected character")
			}
			k := sIs
			if name == "not" {
				k = sNot
			}
			return simple{kind: k, list: list}, next, nil
		case "nth-child", "nth-last-child", "nth-of-type", "nth-last-of-type":
			a, b, ok := parseNth(arg)
			if !ok {
				return simple{}, 0, p.err(j+1, "bad %s argument", name)
			}
			k := map[string]uint8{"nth-child": sNth, "nth-last-child": sNthLast, "nth-of-type": sNthType, "nth-last-of-type": sNthLastType}[name]
			return simple{kind: k, a: a, b: b}, next, nil
		}
		return simple{}, 0, p.err(at, "unsupported pseudo-class :%s()", name)
	}
	k, ok := map[string]uint8{
		"first-child": sFirstChild, "last-child": sLastChild, "only-child": sOnlyChild,
		"first-of-type": sFirstType, "last-of-type": sLastType, "only-of-type": sOnlyType,
		"empty": sEmpty, "checked": sChecked, "modal": sModal, "popover-open": sPopoverOpen, "disabled": sDisabled, "enabled": sEnabled, "focus": sFocus,
	}[name]
	if !ok {
		return simple{}, 0, p.err(at, "unsupported pseudo-class :%s", name)
	}
	return simple{kind: k}, j, nil
}

// pseudoElements are the pseudo-elements a selector may name. They never match
// an element in a DOM query.
var pseudoElements = map[string]bool{"before": true, "after": true, "first-line": true, "first-letter": true,
	"marker": true, "placeholder": true, "selection": true, "backdrop": true}

// matchParen returns the index of the ')' closing the '(' at open, skipping
// strings and escapes.
func (p *selParser) matchParen(open int) (int, error) {
	s := p.src
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, nil
			}
		case '"', '\'':
			q := s[i]
			i++
			for i < len(s) && s[i] != q {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		case '\\':
			i++
		}
	}
	return 0, p.err(open, "unclosed (")
}

// parseNth parses An+B: "odd", "even", an integer, or [+-]?[0-9]*n([+-][0-9]+)?
// with optional spaces around the sign.
func parseNth(arg string) (a, b int, ok bool) {
	t := strings.ToLower(strings.TrimSpace(arg))
	switch t {
	case "":
		return 0, 0, false
	case "odd":
		return 2, 1, true
	case "even":
		return 2, 0, true
	}
	if !strings.Contains(t, "n") {
		v, ok := atoi(t)
		return 0, v, ok
	}
	n := strings.IndexByte(t, 'n')
	switch as := t[:n]; as {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		if a, ok = atoi(as); !ok {
			return 0, 0, false
		}
	}
	rest := strings.TrimSpace(t[n+1:])
	if rest == "" {
		return a, 0, true
	}
	if rest[0] != '+' && rest[0] != '-' {
		return 0, 0, false
	}
	sign := 1
	if rest[0] == '-' {
		sign = -1
	}
	digits := strings.TrimSpace(rest[1:])
	if digits == "" || digits[0] == '+' || digits[0] == '-' {
		return 0, 0, false
	}
	v, ok := atoi(digits)
	return a, sign * v, ok
}

func atoi(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	i, neg := 0, false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		i = 1
	}
	if i >= len(s) {
		return 0, false
	}
	v := 0
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int(s[i]-'0')
		if v > 1<<30 {
			return 0, false
		}
	}
	if neg {
		v = -v
	}
	return v, true
}

// ---- matching -------------------------------------------------------------

type memoKey struct {
	n   *Node
	cs  *complexSel
	idx int
}

type matcher struct {
	d    *Document
	memo map[memoKey]bool // failed chain suffixes, to keep backtracking polynomial
}

// Match reports whether n matches the selector. :focus never matches (a node
// does not know its document); use [Document.Matches] for that.
func (s *Selector) Match(n *Node) bool { return (&matcher{}).matchList(s.list, n) }

func (m *matcher) matchList(list []complexSel, n *Node) bool {
	for i := range list {
		if m.chain(&list[i], len(list[i].parts)-1, n) {
			return true
		}
	}
	return false
}

func (m *matcher) chain(cs *complexSel, idx int, n *Node) bool {
	if n == nil || n.tag == "" || n.id == 1 || !m.compound(cs.parts[idx], n) {
		return false
	}
	if idx == 0 {
		return true
	}
	key := memoKey{n, cs, idx}
	if m.memo[key] {
		return false
	}
	ok := false
	switch cs.combs[idx] {
	case '>':
		ok = m.chain(cs, idx-1, n.parent)
	case ' ':
		for a := n.parent; a != nil && !ok; a = a.parent {
			ok = m.chain(cs, idx-1, a)
		}
	case '+', '~':
		if n.parent == nil {
			break
		}
		kids := n.parent.children
		for i := n.indexInParent() - 1; i >= 0 && !ok; i-- {
			if kids[i].tag == "" {
				continue
			}
			ok = m.chain(cs, idx-1, kids[i])
			if cs.combs[idx] == '+' {
				break
			}
		}
	}
	if !ok {
		if m.memo == nil {
			m.memo = map[memoKey]bool{}
		}
		m.memo[key] = true
	}
	return ok
}

func (m *matcher) compound(c compound, n *Node) bool {
	for i := range c {
		if !m.simple(&c[i], n) {
			return false
		}
	}
	return true
}

func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return strings.ToLower(s)
		}
	}
	return s
}

func (m *matcher) simple(s *simple, n *Node) bool {
	switch s.kind {
	case sAny:
		return true
	case sType:
		if n.ns != "" {
			return n.tag == s.name
		}
		return n.tag == lowerASCII(s.name)
	case sID:
		v, ok := n.attrs.get("id")
		return ok && v == s.name
	case sClass:
		return n.HasClass(s.name)
	case sAttr:
		return matchAttr(s, n)
	case sFirstChild:
		return firstElem(n.parent, n, false) == n
	case sLastChild:
		return lastElem(n.parent, n, false) == n
	case sOnlyChild:
		return firstElem(n.parent, n, false) == n && lastElem(n.parent, n, false) == n
	case sFirstType:
		return firstElem(n.parent, n, true) == n
	case sLastType:
		return lastElem(n.parent, n, true) == n
	case sOnlyType:
		return firstElem(n.parent, n, true) == n && lastElem(n.parent, n, true) == n
	case sNth, sNthType:
		return nthMatch(s.a, s.b, position(n, s.kind == sNthType, false))
	case sNthLast, sNthLastType:
		return nthMatch(s.a, s.b, position(n, s.kind == sNthLastType, true))
	case sEmpty:
		for _, c := range n.children {
			if c.tag != "" || c.data != "" {
				return false
			}
		}
		return true
	case sChecked:
		return isChecked(n)
	case sDisabled:
		return isFormControl(n) && isDisabled(n)
	case sEnabled:
		return isFormControl(n) && !isDisabled(n)
	case sFocus:
		return m.d != nil && m.d.active == n
	case sModal:
		return n.IsModal()
	case sPopoverOpen:
		return n.popoverOpen
	case sNot:
		return !m.matchList(s.list, n)
	case sIs:
		return m.matchList(s.list, n)
	}
	return false
}

// A node with no parent is its own only sibling.
func firstElem(p, like *Node, ofType bool) *Node {
	if p == nil {
		return like
	}
	for _, c := range p.children {
		if c.tag != "" && (!ofType || (c.tag == like.tag && c.ns == like.ns)) {
			return c
		}
	}
	return nil
}

func lastElem(p, like *Node, ofType bool) *Node {
	if p == nil {
		return like
	}
	for i := len(p.children) - 1; i >= 0; i-- {
		c := p.children[i]
		if c.tag != "" && (!ofType || (c.tag == like.tag && c.ns == like.ns)) {
			return c
		}
	}
	return nil
}

// position is n's 1-based place among its element siblings (of its type when
// ofType), counted from the end when fromEnd.
func position(n *Node, ofType, fromEnd bool) int {
	p := n.parent
	if p == nil {
		return 1
	}
	pos := 0
	count := func(c *Node) {
		if c.tag != "" && (!ofType || (c.tag == n.tag && c.ns == n.ns)) {
			pos++
		}
	}
	if fromEnd {
		for i := len(p.children) - 1; i >= 0; i-- {
			count(p.children[i])
			if p.children[i] == n {
				break
			}
		}
	} else {
		for _, c := range p.children {
			count(c)
			if c == n {
				break
			}
		}
	}
	return pos
}

func nthMatch(a, b, pos int) bool {
	if a == 0 {
		return pos == b
	}
	t := pos - b
	return t%a == 0 && t/a >= 0
}

func matchAttr(s *simple, n *Node) bool {
	name := s.name
	if n.ns == "" {
		name = lowerASCII(name)
	}
	have, ok := n.Attr(name)
	if !ok {
		return false
	}
	if s.op == "" {
		return true
	}
	want := s.val
	if s.ci {
		have, want = strings.ToLower(have), strings.ToLower(want)
	}
	switch s.op {
	case "=":
		return have == want
	case "~=":
		if want == "" || strings.ContainsAny(want, " \t\n\r\f") {
			return false
		}
		for _, w := range splitSpace(have) {
			if w == want {
				return true
			}
		}
		return false
	case "|=":
		return have == want || strings.HasPrefix(have, want+"-")
	case "^=":
		return want != "" && strings.HasPrefix(have, want)
	case "$=":
		return want != "" && strings.HasSuffix(have, want)
	case "*=":
		return want != "" && strings.Contains(have, want)
	}
	return false
}

func isChecked(n *Node) bool {
	switch n.tag {
	case "input":
		t, _ := n.attrs.get("type")
		t = strings.ToLower(t)
		if t != "checkbox" && t != "radio" {
			return false
		}
		// The checked attribute sets only the default checkedness (HTML,
		// "selectors"): the property, once set, is what the control is.
		if v, ok := n.props.get("checked"); ok {
			return v == "true"
		}
		_, ok := n.attrs.get("checked")
		return ok
	case "option":
		if v, ok := n.props.get("selected"); ok {
			return v == "true"
		}
		_, ok := n.attrs.get("selected")
		return ok
	}
	return false
}

func isFormControl(n *Node) bool {
	switch n.tag {
	case "button", "input", "select", "textarea", "optgroup", "option", "fieldset":
		return n.ns == ""
	}
	return false
}

// isDisabled follows HTML "actually disabled": the control's own disabled
// attribute, or a disabled fieldset ancestor (outside that fieldset's first
// legend).
func isDisabled(n *Node) bool {
	if !isFormControl(n) {
		return false
	}
	if _, ok := n.attrs.get("disabled"); ok {
		return true
	}
	if n.tag == "option" && n.parent != nil && n.parent.tag == "optgroup" {
		if _, ok := n.parent.attrs.get("disabled"); ok {
			return true
		}
	}
	switch n.tag {
	case "button", "input", "select", "textarea", "fieldset":
		return fieldsetAncestorDisabled(n)
	}
	return false
}

func fieldsetAncestorDisabled(n *Node) bool {
	for x := n; x.parent != nil; x = x.parent {
		p := x.parent
		if p.tag != "fieldset" {
			continue
		}
		if _, ok := p.attrs.get("disabled"); !ok {
			continue
		}
		if x.tag == "legend" {
			first := false
			for _, c := range p.children {
				if c.tag == "legend" {
					first = c == x
					break
				}
			}
			if first {
				continue // controls in the first legend are exempt
			}
		}
		return true
	}
	return false
}

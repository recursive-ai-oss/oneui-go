package cssvalue

import (
	"slices"
	"strconv"
	"strings"
)

// Bounds on one check. A value beyond them is accepted.
const (
	maxTokens = 512
	maxSteps  = 100_000
	maxNest   = 48
)

type tokKind uint8

const (
	tIdent tokKind = iota
	tNumber
	tPercentage
	tDimension
	tString
	tHash
	tURL
	tFunction // args holds its content
	tBlock    // ( ... )
	tDelim
)

type token struct {
	kind tokKind
	text string // as written; for tFunction the name in lower case
	num  float64
	unit string // lower case
	args []token
}

// tokenize splits a value into component values (CSS Syntax 3 section 4). ok is
// false for what it does not read, which is then accepted.
func tokenize(s string) (out []token, ok bool) {
	type frame struct {
		list []token
		fn   token
	}
	var stack []frame
	count := 0
	for i := 0; i < len(s); {
		if count++; count > maxTokens || len(stack) > maxNest {
			return nil, false
		}
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			e := strings.Index(s[i+2:], "*/")
			if e < 0 {
				i = len(s)
				break
			}
			i += e + 4
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(s))
			out = append(out, token{kind: tString, text: s[i:j]})
			i = j
		case c == '#':
			j := i + 1
			for j < len(s) && isWord(s[j]) {
				j++
			}
			out = append(out, token{kind: tHash, text: s[i:j]})
			i = j
		case c == '(':
			stack = append(stack, frame{out, token{kind: tBlock, text: "("}})
			out = nil
			i++
		case c == ')':
			if len(stack) == 0 {
				return nil, false
			}
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f.fn.args = out
			out = append(f.list, f.fn)
			i++
		case c >= '0' && c <= '9' || (c == '.' || c == '+' || c == '-') && startsNumber(s[i:]):
			n, t := number(s[i:])
			out = append(out, t)
			i += n
		case isNameByte(c) || c == '\\':
			j := i
			for j < len(s) && (isNameByte(s[j]) || s[j] == '\\') {
				if s[j] == '\\' {
					return nil, false // an escaped identifier
				}
				j++
			}
			name := s[i:j]
			if j < len(s) && s[j] == '(' {
				lower := strings.ToLower(name)
				if lower == "url" {
					e := strings.IndexByte(s[j:], ')')
					rest := strings.TrimSpace(s[j+1:])
					if e < 0 {
						return nil, false
					}
					if rest != "" && rest[0] != '"' && rest[0] != '\'' {
						out = append(out, token{kind: tURL, text: s[i : j+e+1]})
						i = j + e + 1
						break
					}
				}
				stack = append(stack, frame{out, token{kind: tFunction, text: lower}})
				out = nil
				i = j + 1
				break
			}
			out = append(out, token{kind: tIdent, text: name})
			i = j
		default:
			out = append(out, token{kind: tDelim, text: s[i : i+1]})
			i++
		}
	}
	if len(stack) > 0 {
		return nil, false
	}
	return out, true
}

func isNameByte(c byte) bool { return isWord(c) || c >= 0x80 }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func startsNumber(s string) bool {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s != "" && s[0] == '.' {
		s = s[1:]
	}
	return s != "" && isDigit(s[0])
}

// number reads a number, percentage or dimension and returns its length.
func number(s string) (int, token) {
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	digits := func() {
		for i < len(s) && isDigit(s[i]) {
			i++
		}
	}
	digits()
	if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
		i++
		digits()
	}
	if i+1 < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if s[j] == '+' || s[j] == '-' {
			j++
		}
		if j < len(s) && isDigit(s[j]) {
			i = j
			digits()
		}
	}
	v, _ := strconv.ParseFloat(s[:i], 64) // out of range keeps the infinity
	t := token{kind: tNumber, num: v}
	switch {
	case i < len(s) && s[i] == '%':
		i++
		t.kind = tPercentage
	case i < len(s) && isNameByte(s[i]):
		j := i
		for j < len(s) && isNameByte(s[j]) {
			j++
		}
		t.kind, t.unit = tDimension, strings.ToLower(s[i:j])
		i = j
	}
	t.text = s[:i]
	return i, t
}

// matcher matches one component value list. Matching works on sets of
// positions, so no input makes it backtrack exponentially.
type matcher struct {
	toks  []token
	steps int
	depth int
	gave  bool // out of budget: accept
	// far is the deepest token that failed to match, for the message.
	far   *token
	farAt int
	words []string // keywords tried there
	// lo is the lower bound of the <type [lo,hi]> being expanded, which its
	// definition's own types inherit.
	lo, hi string
}

// ends returns the positions n can end at when it starts at one of from.
func (m *matcher) ends(n *node, from []int) []int {
	if len(from) == 0 || m.gave {
		return nil
	}
	if m.steps += len(from); m.steps > maxSteps || m.depth > maxNest {
		m.gave = true
		return nil
	}
	m.depth++
	defer func() { m.depth-- }()
	switch n.kind {
	case kSeq:
		return m.sequence(n, from)
	case kAlt:
		var out []int
		for _, k := range n.kids {
			out = union(out, m.ends(k, from))
		}
		return out
	case kAll, kAny:
		return m.unordered(n, from)
	case kRep:
		return m.repeat(n, from)
	case kRequired:
		var out []int
		for _, p := range from {
			for _, e := range m.ends(n.kids[0], []int{p}) {
				if e > p {
					out = union(out, []int{e})
				}
			}
		}
		return out
	case kProp:
		if d, ok := propertySyntax[n.word]; ok {
			if g := definition("'"+n.word, d); g != nil {
				return m.ends(g, from)
			}
		}
		return m.anyOne(from)
	case kType:
		return m.typ(n, from)
	}
	var out []int
	for _, p := range from {
		if m.one(n, p) {
			out = union(out, []int{p + 1})
		}
	}
	return out
}

// sequence matches the components in order. A comma is left out when nothing
// stands before it, or when everything after it is left out (CSS Values 4
// section 2.1).
func (m *matcher) sequence(n *node, from []int) []int {
	commas := slices.ContainsFunc(n.kids, isComma)
	if !commas {
		for _, k := range n.kids {
			from = m.ends(k, from)
		}
		return from
	}
	var out []int
	for _, start := range from {
		cur := []int{start}
		for i, k := range n.kids {
			next := m.ends(k, cur)
			if isComma(k) {
				rest := !slices.ContainsFunc(n.kids[i+1:], func(x *node) bool { return !nullable(x, 0) })
				for _, p := range cur {
					if p == start || rest {
						next = union(next, []int{p})
					}
				}
			}
			cur = next
		}
		out = union(out, cur)
	}
	return out
}

func isComma(n *node) bool { return n.kind == kDelim && n.word == "," }

// one matches the single token at p against a leaf node.
func (m *matcher) one(n *node, p int) bool {
	if p >= len(m.toks) {
		return false
	}
	t := &m.toks[p]
	ok := false
	switch n.kind {
	case kKeyword:
		if n.word[0] >= '0' && n.word[0] <= '9' {
			ok = t.kind == tNumber && t.text == n.word
			break
		}
		ok = t.kind == tIdent && strings.EqualFold(t.text, n.word)
		if !ok {
			m.miss(p, n.word)
		}
	case kDelim:
		ok = t.kind == tDelim && t.text == n.word
	case kFunc:
		ok = t.kind == tFunction && t.text == n.word && (len(n.kids) == 0 || m.whole(n.kids[0], t.args))
	case kBlock:
		ok = t.kind == tBlock && m.whole(n.kids[0], t.args)
	}
	if !ok {
		m.miss(p, "")
	}
	return ok
}

func (m *matcher) miss(p int, word string) {
	if m.depth < 0 || p >= len(m.toks) {
		return
	}
	switch {
	case m.far == nil || p > m.farAt:
		m.far, m.farAt, m.words = &m.toks[p], p, m.words[:0]
	case p < m.farAt:
		return
	}
	if word != "" && len(m.words) < 256 && m.far == &m.toks[p] {
		m.words = append(m.words, word)
	}
}

// whole matches the arguments of a function or block.
func (m *matcher) whole(n *node, args []token) bool {
	// Substitution and math functions stand for values the definition cannot see.
	for _, a := range args {
		if a.kind == tFunction && mathFunctions[a.text] && len(args) == 1 {
			return true
		}
	}
	saved, at := m.toks, m.farAt
	far, words := m.far, m.words
	m.toks, m.far, m.words = args, nil, nil
	ok := slices.Contains(m.ends(n, []int{0}), len(args))
	m.toks, m.farAt, m.far, m.words = saved, at, far, words
	return ok
}

func (m *matcher) anyOne(from []int) []int {
	var out []int
	for _, p := range from {
		if p < len(m.toks) {
			out = union(out, []int{p + 1})
		}
	}
	return out
}

func (m *matcher) unordered(n *node, from []int) []int {
	if len(n.kids) > 60 {
		m.gave = true
		return nil
	}
	type state struct {
		pos  int
		used uint64
	}
	full := uint64(1)<<len(n.kids) - 1
	var out []int
	seen := map[state]bool{}
	var queue []state
	for _, p := range from {
		queue = append(queue, state{p, 0})
	}
	// A component that may be empty counts as matched without being used.
	var optional uint64
	for i, k := range n.kids {
		if nullable(k, 0) {
			optional |= 1 << i
		}
	}
	for len(queue) > 0 && !m.gave {
		s := queue[0]
		queue = queue[1:]
		if n.kind == kAny && s.used != 0 || n.kind == kAll && s.used|optional == full {
			out = union(out, []int{s.pos})
		}
		for i, k := range n.kids {
			if s.used&(1<<i) != 0 {
				continue
			}
			for _, e := range m.ends(k, []int{s.pos}) {
				next := state{e, s.used | 1<<i}
				if e > s.pos && !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	return out
}

func nullable(n *node, depth int) bool {
	if depth > 8 {
		return false
	}
	switch n.kind {
	case kRep:
		return n.min == 0 || nullable(n.kids[0], depth+1)
	case kSeq, kAll:
		for _, k := range n.kids {
			if !nullable(k, depth+1) {
				return false
			}
		}
		return true
	case kAlt, kAny:
		for _, k := range n.kids {
			if nullable(k, depth+1) {
				return true
			}
		}
	}
	return false
}

func (m *matcher) repeat(n *node, from []int) []int {
	var out []int
	if n.min == 0 {
		out = union(out, from)
	}
	cur := from
	for i := 1; len(cur) > 0 && (n.max < 0 || i <= n.max) && i <= len(m.toks)+1; i++ {
		if n.commas && i > 1 {
			var next []int
			for _, p := range cur {
				if p < len(m.toks) && m.toks[p].kind == tDelim && m.toks[p].text == "," {
					next = append(next, p+1)
				} else {
					m.miss(p, "")
				}
			}
			cur = next
		}
		cur = m.ends(n.kids[0], cur)
		if i >= n.min {
			before := len(out)
			out = union(out, cur)
			if len(out) == before && i > n.min {
				break
			}
		}
	}
	return out
}

// union merges two sorted position sets.
func union(a, b []int) []int {
	for _, x := range b {
		if i, ok := slices.BinarySearch(a, x); !ok {
			a = slices.Insert(a, i, x)
		}
	}
	return a
}

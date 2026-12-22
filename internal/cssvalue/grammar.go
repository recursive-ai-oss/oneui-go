package cssvalue

import (
	"strconv"
	"strings"
	"sync"
)

type kind uint8

const (
	kKeyword kind = iota
	kType         // <name>, not expanded until matched
	kProp         // <'name'>
	kFunc         // name( kids[0] )
	kBlock        // ( kids[0] )
	kDelim        // a literal such as , or /
	kSeq
	kAlt
	kAny // a || b
	kAll // a && b
	kRep
	kRequired // [ ... ]!
)

type node struct {
	kind     kind
	word     string // keyword, type, property, function or delimiter
	lo, hi   string // range of a numeric type, "" when open
	kids     []*node
	min, max int // kRep bounds; max < 0 is unbounded
	commas   bool
}

// The definitions are parsed once, when first used.
var (
	mu     sync.Mutex
	parsed = map[string]*node{}
)

func definition(key, syntax string) *node {
	mu.Lock()
	defer mu.Unlock()
	n, ok := parsed[key]
	if !ok {
		p := &gparser{s: syntax}
		n = p.alternatives()
		if p.space(); p.bad || p.i != len(p.s) {
			n = nil // a definition this reader does not understand matches anything
		}
		parsed[key] = n
	}
	return n
}

// gparser reads a value definition. The combinators bind, from the tightest:
// juxtaposition, &&, ||, | (CSS Values 4 section 2.2).
type gparser struct {
	s   string
	i   int
	bad bool
}

func (p *gparser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\n' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *gparser) eat(t string) bool {
	p.space()
	if strings.HasPrefix(p.s[p.i:], t) {
		p.i += len(t)
		return true
	}
	return false
}

func (p *gparser) list(k kind, sep string, item func() *node) *node {
	first := item()
	n := &node{kind: k, kids: []*node{first}}
	for !p.bad {
		p.space()
		rest := p.s[p.i:]
		if !strings.HasPrefix(rest, sep) || sep == "|" && strings.HasPrefix(rest, "||") {
			break
		}
		p.i += len(sep)
		n.kids = append(n.kids, item())
	}
	if len(n.kids) == 1 {
		return first
	}
	return n
}

func (p *gparser) alternatives() *node {
	return p.list(kAlt, "|", func() *node {
		return p.list(kAny, "||", func() *node {
			return p.list(kAll, "&&", p.sequence)
		})
	})
}

func (p *gparser) sequence() *node {
	n := &node{kind: kSeq}
	for !p.bad {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] == '|' || p.s[p.i] == ']' || p.s[p.i] == ')' || strings.HasPrefix(p.s[p.i:], "&&") {
			break
		}
		n.kids = append(n.kids, p.multiplied())
	}
	switch len(n.kids) {
	case 0:
		p.bad = true
	case 1:
		return n.kids[0]
	}
	return n
}

func (p *gparser) multiplied() *node {
	n := p.atom()
	for !p.bad && p.i < len(p.s) {
		switch c := p.s[p.i]; c {
		case '?':
			p.i++
			n = &node{kind: kRep, kids: []*node{n}, min: 0, max: 1}
		case '*':
			p.i++
			n = &node{kind: kRep, kids: []*node{n}, min: 0, max: -1}
		case '+':
			p.i++
			n = &node{kind: kRep, kids: []*node{n}, min: 1, max: -1}
		case '!':
			p.i++
			n = &node{kind: kRequired, kids: []*node{n}}
		case '#':
			p.i++
			r := &node{kind: kRep, kids: []*node{n}, min: 1, max: -1, commas: true}
			if p.i < len(p.s) && p.s[p.i] == '{' {
				r.min, r.max = p.bounds()
			}
			n = r
		case '{':
			r := &node{kind: kRep, kids: []*node{n}}
			r.min, r.max = p.bounds()
			n = r
		default:
			return n
		}
	}
	return n
}

// bounds reads {a}, {a,} or {a,b}.
func (p *gparser) bounds() (int, int) {
	end := strings.IndexByte(p.s[p.i:], '}')
	if end < 0 {
		p.bad = true
		return 0, 0
	}
	lo, hi, comma := strings.Cut(p.s[p.i+1:p.i+end], ",")
	p.i += end + 1
	a, err := strconv.Atoi(strings.TrimSpace(lo))
	if err != nil {
		p.bad = true
	}
	b := a
	if comma {
		b = -1
		if h := strings.TrimSpace(hi); h != "" && h != "∞" {
			if b, err = strconv.Atoi(h); err != nil {
				p.bad = true
			}
		}
	}
	return a, b
}

func isWord(c byte) bool {
	return c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func (p *gparser) word() string {
	a := p.i
	for p.i < len(p.s) && isWord(p.s[p.i]) {
		p.i++
	}
	return p.s[a:p.i]
}

func (p *gparser) group(close string) *node {
	n := p.alternatives()
	if !p.eat(close) {
		p.bad = true
	}
	return n
}

func (p *gparser) atom() *node {
	p.space()
	switch c := p.s[p.i]; {
	case c == '[':
		p.i++
		return p.group("]")
	case c == '(':
		p.i++
		return &node{kind: kBlock, kids: []*node{p.group(")")}}
	case c == '\'':
		end := strings.IndexByte(p.s[p.i+1:], '\'')
		if end < 0 {
			p.bad = true
			return &node{}
		}
		lit := p.s[p.i+1 : p.i+1+end]
		p.i += end + 2
		if lit == "(" {
			return &node{kind: kBlock, kids: []*node{p.group("')'")}}
		}
		return &node{kind: kDelim, word: lit}
	case c == '<':
		end := strings.IndexByte(p.s[p.i:], '>')
		if end < 0 {
			p.bad = true
			return &node{}
		}
		inner := p.s[p.i+1 : p.i+end]
		p.i += end + 1
		if name, ok := strings.CutPrefix(inner, "'"); ok {
			name, _, _ = strings.Cut(name, "'")
			return &node{kind: kProp, word: name}
		}
		n := &node{kind: kType}
		n.word, inner, _ = strings.Cut(inner, " ")
		if r, ok := strings.CutPrefix(strings.TrimSpace(inner), "["); ok {
			lo, hi, _ := strings.Cut(strings.TrimSuffix(r, "]"), ",")
			n.lo, n.hi = strings.TrimSpace(lo), strings.TrimSpace(hi)
		}
		return n
	case isWord(c):
		w := p.word()
		if p.i < len(p.s) && p.s[p.i] == '(' {
			p.i++
			f := &node{kind: kFunc, word: strings.ToLower(w)}
			if !p.eat(")") {
				f.kids = []*node{p.group(")")}
			}
			return f
		}
		return &node{kind: kKeyword, word: strings.ToLower(w)}
	default:
		p.i++
		return &node{kind: kDelim, word: string(c)}
	}
}

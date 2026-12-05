package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// A selector is a comma-separated list of complex selectors, each a chain of
// compound selectors joined by descendant (space), child (>), next-sibling
// (+) or subsequent-sibling (~) combinators (Selectors Level 4, sections 4
// and 15). Compounds hold a type (an element kind or *), #id, .class and the
// pseudo-classes :first-child :last-child :nth-child() :disabled :enabled
// :hover :focus :active :root and :not().

const maxSelectorLen = 4096

type pseudo struct {
	name   string
	a, b   int       // an+b of :nth-child
	negate *compound // :not(...)
}

type compound struct {
	kind    string // "" or "*" matches any
	id      string
	hasID   bool
	classes []string
	pseudos []pseudo
}

type complexSel struct {
	parts []compound
	combs []byte // combs[i] joins parts[i] and parts[i+1]: ' ', '>', '+', '~'
}

type selectorList []complexSel

func parseSelector(s string) (selectorList, error) {
	if len(s) > maxSelectorLen {
		return nil, selErr("selector longer than %d bytes", maxSelectorLen)
	}
	if !utf8.ValidString(s) {
		return nil, selErr("selector is not valid UTF-8")
	}
	var list selectorList
	p := &selParser{s: s}
	for {
		c, err := p.complex()
		if err != nil {
			return nil, err
		}
		list = append(list, c)
		p.ws()
		if p.i >= len(p.s) {
			return list, nil
		}
		if p.s[p.i] != ',' {
			return nil, selErr("unexpected %q at %d in %q", p.s[p.i], p.i, s)
		}
		p.i++
	}
}

func selErr(f string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrSelector, fmt.Sprintf(f, a...))
}

type selParser struct {
	s     string
	i     int
	depth int
}

func (p *selParser) ws() bool {
	st := p.i
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n') {
		p.i++
	}
	return p.i > st
}

func isIdentByte(c byte, first bool) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '-', c >= 0x80:
		return true
	case c >= '0' && c <= '9':
		return !first
	}
	return false
}

func (p *selParser) ident() (string, error) {
	var b strings.Builder
	first := true
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '\\' && p.i+1 < len(p.s) {
			// CSS escape: a backslash makes the next character literal.
			_, n := utf8.DecodeRuneInString(p.s[p.i+1:])
			b.WriteString(p.s[p.i+1 : p.i+1+n])
			p.i += 1 + n
			first = false
			continue
		}
		if !isIdentByte(c, first) {
			break
		}
		b.WriteByte(c)
		p.i++
		first = false
	}
	if b.Len() == 0 {
		return "", selErr("expected a name at %d in %q", p.i, p.s)
	}
	return b.String(), nil
}

func (p *selParser) complex() (complexSel, error) {
	var cs complexSel
	p.ws()
	for {
		c, err := p.compound()
		if err != nil {
			return cs, err
		}
		cs.parts = append(cs.parts, c)
		sp := p.ws()
		if p.i >= len(p.s) || p.s[p.i] == ',' || p.s[p.i] == ')' {
			return cs, nil
		}
		comb := byte(' ')
		if strings.IndexByte(">+~", p.s[p.i]) >= 0 {
			comb = p.s[p.i]
			p.i++
			p.ws()
		} else if !sp {
			return cs, selErr("unexpected %q at %d in %q", p.s[p.i], p.i, p.s)
		}
		cs.combs = append(cs.combs, comb)
	}
}

func (p *selParser) compound() (compound, error) {
	var c compound
	start := p.i
	if p.i < len(p.s) && p.s[p.i] == '*' {
		c.kind = "*"
		p.i++
	} else if p.i < len(p.s) && isIdentByte(p.s[p.i], true) || p.i < len(p.s) && p.s[p.i] == '\\' {
		k, err := p.ident()
		if err != nil {
			return c, err
		}
		c.kind = k
	}
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case '#':
			p.i++
			id, err := p.ident()
			if err != nil {
				return c, err
			}
			c.id, c.hasID = id, true
		case '.':
			p.i++
			n, err := p.ident()
			if err != nil {
				return c, err
			}
			c.classes = append(c.classes, n)
		case ':':
			p.i++
			ps, err := p.pseudo()
			if err != nil {
				return c, err
			}
			c.pseudos = append(c.pseudos, ps)
		default:
			if p.i == start {
				return c, selErr("expected a selector at %d in %q", p.i, p.s)
			}
			return c, nil
		}
	}
	if p.i == start {
		return c, selErr("empty selector")
	}
	return c, nil
}

func (p *selParser) pseudo() (pseudo, error) {
	name, err := p.ident()
	if err != nil {
		return pseudo{}, err
	}
	name = strings.ToLower(name)
	switch name {
	case "first-child", "last-child", "disabled", "enabled", "hover", "focus", "active", "root":
		return pseudo{name: name}, nil
	case "nth-child", "not":
		if p.i >= len(p.s) || p.s[p.i] != '(' {
			return pseudo{}, selErr(":%s needs an argument", name)
		}
		p.i++
		if p.depth++; p.depth > 8 {
			return pseudo{}, selErr("selector nested too deeply")
		}
		defer func() { p.depth-- }()
		if name == "not" {
			p.ws()
			c, err := p.compound()
			if err != nil {
				return pseudo{}, err
			}
			p.ws()
			if p.i >= len(p.s) || p.s[p.i] != ')' {
				return pseudo{}, selErr("missing ) in %q", p.s)
			}
			p.i++
			return pseudo{name: name, negate: &c}, nil
		}
		end := strings.IndexByte(p.s[p.i:], ')')
		if end < 0 {
			return pseudo{}, selErr("missing ) in %q", p.s)
		}
		a, b, ok := parseNth(strings.TrimSpace(p.s[p.i : p.i+end]))
		if !ok {
			return pseudo{}, selErr("bad :nth-child argument %q", p.s[p.i:p.i+end])
		}
		p.i += end + 1
		return pseudo{name: name, a: a, b: b}, nil
	}
	return pseudo{}, selErr("unknown pseudo-class :%s", name)
}

// parseNth parses odd, even, an+b, an, n and b (Selectors Level 4, 14.3).
func parseNth(s string) (a, b int, ok bool) {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	switch s {
	case "":
		return 0, 0, false
	case "odd":
		return 2, 1, true
	case "even":
		return 2, 0, true
	}
	atoi := func(t string) (int, bool) {
		if t == "" || len(t) > 9 {
			return 0, false
		}
		n := 0
		for _, c := range t {
			if c < '0' || c > '9' {
				return 0, false
			}
			n = n*10 + int(c-'0')
		}
		return n, true
	}
	i := strings.IndexByte(s, 'n')
	if i < 0 {
		n, ok := atoi(strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-"))
		if !ok {
			return 0, 0, false
		}
		if s[0] == '-' {
			n = -n
		}
		return 0, n, true
	}
	as := s[:i]
	switch as {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		n, ok := atoi(strings.TrimPrefix(strings.TrimPrefix(as, "+"), "-"))
		if !ok {
			return 0, 0, false
		}
		a = n
		if as[0] == '-' {
			a = -n
		}
	}
	rest := s[i+1:]
	if rest == "" {
		return a, 0, true
	}
	if rest[0] != '+' && rest[0] != '-' {
		return 0, 0, false
	}
	n, ok2 := atoi(rest[1:])
	if !ok2 {
		return 0, 0, false
	}
	if rest[0] == '-' {
		n = -n
	}
	return a, n, true
}

// specificity packs (ids, classes+pseudos, types) as in Selectors Level 4, 17.
func (c complexSel) specificity() int {
	var ids, cls, typ int
	for _, p := range c.parts {
		ids, cls, typ = p.addSpec(ids, cls, typ)
	}
	return ids<<20 | cls<<10 | typ
}

func (c compound) addSpec(ids, cls, typ int) (int, int, int) {
	if c.hasID {
		ids++
	}
	cls += len(c.classes)
	for _, p := range c.pseudos {
		if p.negate != nil {
			ids, cls, typ = p.negate.addSpec(ids, cls, typ)
		} else {
			cls++
		}
	}
	if c.kind != "" && c.kind != "*" {
		typ++
	}
	return ids, cls, typ
}

func (c compound) matches(e *Element) bool {
	if c.kind != "" && c.kind != "*" && c.kind != e.kind {
		return false
	}
	if c.hasID && c.id != e.id {
		return false
	}
	for _, cl := range c.classes {
		if !e.HasClass(cl) {
			return false
		}
	}
	for _, p := range c.pseudos {
		if !p.matches(e) {
			return false
		}
	}
	return true
}

func (p pseudo) matches(e *Element) bool {
	switch p.name {
	case "first-child":
		return e.parent != nil && e.parent.children[0] == e
	case "last-child":
		return e.parent != nil && e.parent.children[len(e.parent.children)-1] == e
	case "nth-child":
		if e.parent == nil {
			return false
		}
		pos := e.index() + 1
		if p.a == 0 {
			return pos == p.b
		}
		d := pos - p.b
		return d%p.a == 0 && d/p.a >= 0
	case "disabled":
		return !e.EffectivelyEnabled()
	case "enabled":
		return e.EffectivelyEnabled()
	case "hover":
		return e.hovered
	case "focus":
		return e.IsFocused()
	case "active":
		return e.pressed
	case "root":
		return e.parent == nil
	case "not":
		return !p.negate.matches(e)
	}
	return false
}

// matches reports whether e matches the complex selector, matching from the
// rightmost compound leftwards.
func (c complexSel) matches(e *Element) bool { return c.matchAt(e, len(c.parts)-1) }

func (c complexSel) matchAt(e *Element, i int) bool {
	if !c.parts[i].matches(e) {
		return false
	}
	if i == 0 {
		return true
	}
	switch c.combs[i-1] {
	case '>':
		return e.parent != nil && c.matchAt(e.parent, i-1)
	case ' ':
		for a := e.parent; a != nil; a = a.parent {
			if c.matchAt(a, i-1) {
				return true
			}
		}
	case '+':
		if k := e.index(); k > 0 {
			return c.matchAt(e.parent.children[k-1], i-1)
		}
	case '~':
		if e.parent != nil {
			for k := e.index() - 1; k >= 0; k-- {
				if c.matchAt(e.parent.children[k], i-1) {
					return true
				}
			}
		}
	}
	return false
}

func (l selectorList) matches(e *Element) bool {
	for _, c := range l {
		if c.matches(e) {
			return true
		}
	}
	return false
}

// IDSelector returns a selector matching exactly the element whose id is id,
// escaping characters that are not valid in a CSS identifier.
func IDSelector(id string) string {
	var b strings.Builder
	b.WriteByte('#')
	for i := 0; i < len(id); {
		r, n := utf8.DecodeRuneInString(id[i:])
		c := id[i]
		if r >= 0x80 || isIdentByte(c, i == 0) {
			b.WriteString(id[i : i+n])
		} else {
			b.WriteByte('\\')
			b.WriteString(id[i : i+n])
		}
		i += n
	}
	return b.String()
}

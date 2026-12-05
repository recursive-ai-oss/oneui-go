package template

import (
	"strings"
	"unicode/utf8"
)

// voidElements are the HTML elements that never have an end tag (HTML
// Standard, "void elements").
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

// IsVoid reports whether tag is an HTML void element.
func IsVoid(tag string) bool { return voidElements[tag] }

type parser struct {
	src   string
	lines []int // byte offset of the start of every line
	pos   int
	err   *Error
	depth int
}

// Parse parses a template. It returns either a tree or the first syntax
// error, always an *[Error] with the OUI0004 diagnostic (not well formed).
//
// Whitespace follows the markup rules: text that touches a tag and spans a
// line break is dropped; any other run of whitespace collapses to one space.
// The entities &amp; &lt; &gt; &quot; &apos; &nbsp; and numeric references are
// decoded in text and attribute values. "{{" and "}}" in text are literal
// braces.
func Parse(src string) (*Template, error) {
	p := &parser{src: src, lines: lineStarts(src)}
	if len(src) > MaxSource {
		return nil, p.errAt(0, "OUI0004", "template is too large")
	}
	root := &Element{}
	p.parseChildren(root, "")
	if p.err != nil {
		return nil, p.err
	}
	return &Template{Children: root.Children}, nil
}

func lineStarts(s string) []int {
	l := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			l = append(l, i+1)
		}
	}
	return l
}

// errAt makes an error at a byte offset.
func (p *parser) errAt(off int, id, msg string) *Error {
	pos := p.at(off)
	return &Error{ID: id, Line: pos.Line, Col: pos.Col, Offset: pos.Offset, Msg: msg}
}

// at converts a byte offset to a Pos.
func (p *parser) at(off int) Pos { return PosAt(p.src, p.lines, off) }

// PosAt converts a byte offset in src to a position. lines is the result of
// LineStarts(src).
func PosAt(src string, lines []int, off int) Pos {
	if off > len(src) {
		off = len(src)
	}
	lo, hi := 0, len(lines)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if lines[mid] <= off {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return Pos{Offset: off, Line: lo + 1, Col: utf8.RuneCountInString(src[lines[lo]:off]) + 1}
}

// LineStarts returns the byte offset of the start of every line of src.
func LineStarts(src string) []int { return lineStarts(src) }

func (p *parser) fail(off int, msg string) {
	if p.err == nil {
		p.err = p.errAt(off, "OUI0004", msg)
	}
}

func isNameStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isSpace(c byte) bool     { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// parseChildren parses nodes into parent until the end tag of parentTag (or
// the end of the file when parentTag is empty).
func (p *parser) parseChildren(parent *Element, parentTag string) {
	textStart := p.pos
	flush := func(end int, touchEnd bool) {
		if end > textStart {
			if t := p.text(textStart, end, textStart == 0 || p.afterTag(textStart), touchEnd); t != nil {
				parent.Children = append(parent.Children, t)
			}
		}
	}
	for p.pos < len(p.src) && p.err == nil {
		c := p.src[p.pos]
		switch {
		case c == '{':
			if strings.HasPrefix(p.src[p.pos:], "{{") {
				p.pos += 2
				continue
			}
			if _, ok := p.scanBraces(p.pos); !ok {
				p.fail(p.pos, "unterminated '{': write '{{' for a literal brace")
				return
			}
			end, _ := p.scanBraces(p.pos)
			p.pos = end + 1
		case c == '<' && strings.HasPrefix(p.src[p.pos:], "<!--"):
			flush(p.pos, true)
			end := strings.Index(p.src[p.pos+4:], "-->")
			if end < 0 {
				p.fail(p.pos, "unterminated comment")
				return
			}
			p.pos += 4 + end + 3
			textStart = p.pos
		case c == '<' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '/':
			flush(p.pos, true)
			start := p.pos
			j := p.pos + 2
			for j < len(p.src) && !isSpace(p.src[j]) && p.src[j] != '>' {
				j++
			}
			name := p.src[p.pos+2 : j]
			for j < len(p.src) && isSpace(p.src[j]) {
				j++
			}
			if j >= len(p.src) || p.src[j] != '>' {
				p.fail(start, "malformed end tag")
				return
			}
			p.pos = j + 1
			if parentTag == "" || name != parentTag {
				if voidElements[name] {
					p.fail(start, "void element <"+name+"> has no end tag")
				} else if parentTag == "" {
					p.fail(start, "end tag </"+name+"> has no matching start tag")
				} else {
					p.fail(start, "end tag </"+name+"> does not match <"+parentTag+">")
				}
				return
			}
			return
		case c == '<' && p.pos+1 < len(p.src) && isNameStart(p.src[p.pos+1]):
			flush(p.pos, true)
			el := p.parseElement()
			if p.err != nil {
				return
			}
			parent.Children = append(parent.Children, el)
			textStart = p.pos
		default:
			p.pos++
		}
	}
	if p.err != nil {
		return
	}
	flush(len(p.src), true)
	if parentTag != "" {
		// the caller reports the unclosed tag at its start
		p.pos = -1
	}
}

// afterTag reports whether the text starting at off directly follows a tag.
func (p *parser) afterTag(off int) bool {
	return off > 0 && (p.src[off-1] == '>')
}

// parseElement parses a start tag at p.pos and its content.
func (p *parser) parseElement() *Element {
	start := p.pos
	el := &Element{Pos: p.at(start)}
	p.pos++
	j := p.pos
	for j < len(p.src) && !isSpace(p.src[j]) && p.src[j] != '>' && p.src[j] != '/' {
		j++
	}
	el.Tag = p.src[p.pos:j]
	p.pos = j
	if p.depth >= MaxDepth {
		p.fail(start, "elements are nested too deeply")
		return el
	}
	// attributes
	for {
		for p.pos < len(p.src) && isSpace(p.src[p.pos]) {
			p.pos++
		}
		if p.pos >= len(p.src) {
			p.fail(start, "unterminated tag <"+el.Tag+">")
			return el
		}
		c := p.src[p.pos]
		if c == '>' {
			p.pos++
			break
		}
		if c == '/' {
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '>' {
				el.SelfClosing = true
				p.pos += 2
				break
			}
			p.fail(p.pos, "unexpected '/' in tag")
			return el
		}
		a, ok := p.parseAttr()
		if !ok {
			return el
		}
		el.Attrs = append(el.Attrs, a)
	}
	if voidElements[el.Tag] {
		el.Void = true
		return el
	}
	if el.SelfClosing {
		return el
	}
	p.depth++
	p.parseChildren(el, el.Tag)
	p.depth--
	if p.err == nil && p.pos == -1 {
		p.pos = len(p.src)
		p.fail(start, "unclosed <"+el.Tag+">")
	}
	return el
}

func (p *parser) parseAttr() (Attr, bool) {
	a := Attr{Pos: p.at(p.pos)}
	j := p.pos
	for j < len(p.src) && !isSpace(p.src[j]) && p.src[j] != '=' && p.src[j] != '>' && !(p.src[j] == '/' && j+1 < len(p.src) && p.src[j+1] == '>') {
		j++
	}
	if j == p.pos {
		p.fail(p.pos, "bad attribute")
		return a, false
	}
	a.Name = p.src[p.pos:j]
	p.pos = j
	k := j
	for k < len(p.src) && isSpace(p.src[k]) {
		k++
	}
	if k >= len(p.src) || p.src[k] != '=' {
		return a, true
	}
	k++
	for k < len(p.src) && isSpace(p.src[k]) {
		k++
	}
	a.HasValue = true
	if k >= len(p.src) {
		p.fail(a.Pos.Offset, "attribute has no value")
		return a, false
	}
	q := p.src[k]
	if q == '"' || q == '\'' {
		a.Quote = q
		k++
	}
	a.ValuePos = p.at(k)
	// scan the value, taking care of {expr} bindings that may contain quotes
	i := k
	for {
		if i >= len(p.src) {
			p.fail(a.Pos.Offset, "unterminated attribute value")
			return a, false
		}
		c := p.src[i]
		if a.Quote != 0 && c == a.Quote {
			break
		}
		if a.Quote == 0 && (isSpace(c) || c == '>' || (c == '/' && i+1 < len(p.src) && p.src[i+1] == '>')) {
			break
		}
		if c == '{' {
			if strings.HasPrefix(p.src[i:], "{{") {
				i += 2
				continue
			}
			end, ok := p.scanBraces(i)
			if !ok {
				p.fail(i, "unterminated '{': write '{{' for a literal brace")
				return a, false
			}
			i = end + 1
			continue
		}
		i++
	}
	a.Value = p.parts(k, i, false, false, false)
	if a.Quote != 0 {
		i++
	}
	p.pos = i
	return a, true
}

// scanBraces returns the offset of the '}' that matches the '{' at off,
// reading Go strings, raw strings and runes so that braces inside them do not
// count.
func (p *parser) scanBraces(off int) (int, bool) {
	depth := 0
	s := p.src
	for i := off; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, true
			}
		case '"':
			i++
			for i < len(s) && s[i] != '"' && s[i] != '\n' {
				if s[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(s) || s[i] != '"' {
				return 0, false
			}
		case '`':
			e := strings.IndexByte(s[i+1:], '`')
			if e < 0 {
				return 0, false
			}
			i += 1 + e
		case '\'':
			// a rune literal; an apostrophe that does not close within a few bytes is plain text
			e := i + 1
			if e < len(s) && s[e] == '\\' {
				e++
			}
			if e < len(s) {
				_, n := utf8.DecodeRuneInString(s[e:])
				e += n
				for e < len(s) && s[e] != '\'' && e-i < 12 && s[e] != '}' {
					e++
				}
			}
			if e < len(s) && s[e] == '\'' {
				i = e
			}
		}
	}
	return 0, false
}

// text builds the Text node for src[start:end], or nil when nothing is left
// after whitespace handling.
func (p *parser) text(start, end int, touchStart, touchEnd bool) *Text {
	parts := p.parts(start, end, true, touchStart, touchEnd)
	if len(parts) == 0 {
		return nil
	}
	return &Text{Pos: p.at(start), Parts: parts}
}

// parts splits src[start:end] into literal and bound parts. When collapse is
// true, whitespace is normalised as for text.
func (p *parser) parts(start, end int, collapse, touchStart, touchEnd bool) []Part {
	var parts []Part
	var lit strings.Builder
	s := p.src
	flushLit := func() {
		if lit.Len() > 0 {
			parts = append(parts, Part{Lit: lit.String()})
			lit.Reset()
		}
	}
	for i := start; i < end; {
		c := s[i]
		switch {
		case c == '{' && strings.HasPrefix(s[i:end], "{{"):
			lit.WriteByte('{')
			i += 2
		case c == '}' && strings.HasPrefix(s[i:end], "}}"):
			lit.WriteByte('}')
			i += 2
		case c == '{':
			e, ok := p.scanBraces(i)
			if !ok || e >= end {
				e = end - 1
			}
			flushLit()
			parts = append(parts, Part{Expr: &Expr{
				Src: s[i+1 : e], Open: p.at(i), Start: p.at(i + 1), Close: p.at(e),
			}})
			i = e + 1
		case c == '&':
			if r, n := decodeEntity(s[i:end]); n > 0 {
				lit.WriteString(r)
				i += n
			} else {
				lit.WriteByte(c)
				i++
			}
		default:
			lit.WriteByte(c)
			i++
		}
	}
	flushLit()
	if !collapse {
		return parts
	}
	return collapseWS(parts, touchStart, touchEnd)
}

// collapseWS applies the whitespace rule to the literal parts of a text.
// Entities decoded to a space (&nbsp;) were decoded before and are kept: they
// are written as U+00A0, which is not collapsed.
func collapseWS(parts []Part, touchStart, touchEnd bool) []Part {
	out := parts[:0:0]
	for i, pt := range parts {
		if pt.Expr != nil {
			out = append(out, pt)
			continue
		}
		s := pt.Lit
		var b strings.Builder
		for j := 0; j < len(s); {
			if !isSpace(s[j]) {
				b.WriteByte(s[j])
				j++
				continue
			}
			k := j
			nl := false
			for k < len(s) && isSpace(s[k]) {
				if s[k] == '\n' {
					nl = true
				}
				k++
			}
			atStart := i == 0 && j == 0
			atEnd := i == len(parts)-1 && k == len(s)
			if nl && ((atStart && touchStart) || (atEnd && touchEnd)) {
				// dropped
			} else {
				b.WriteByte(' ')
			}
			j = k
		}
		if b.Len() > 0 {
			out = append(out, Part{Lit: b.String()})
		}
	}
	return out
}

var entities = map[string]string{"amp": "&", "lt": "<", "gt": ">", "quot": "\"", "apos": "'", "nbsp": "\u00a0"}

// decodeEntity decodes a character reference at the start of s and returns
// its text and length, or 0 when s does not start with a known one.
func decodeEntity(s string) (string, int) {
	e := strings.IndexByte(s, ';')
	if e < 2 || e > 10 {
		return "", 0
	}
	name := s[1:e]
	if r, ok := entities[name]; ok {
		return r, e + 1
	}
	if name[0] == '#' {
		var v rune
		digits := name[1:]
		base := rune(10)
		if len(digits) > 0 && (digits[0] == 'x' || digits[0] == 'X') {
			base, digits = 16, digits[1:]
		}
		if digits == "" {
			return "", 0
		}
		for _, d := range digits {
			var n rune
			switch {
			case d >= '0' && d <= '9':
				n = d - '0'
			case base == 16 && d >= 'a' && d <= 'f':
				n = d - 'a' + 10
			case base == 16 && d >= 'A' && d <= 'F':
				n = d - 'A' + 10
			default:
				return "", 0
			}
			v = v*base + n
			if v > utf8.MaxRune {
				return "", 0
			}
		}
		if !utf8.ValidRune(v) {
			return "", 0
		}
		return string(v), e + 1
	}
	return "", 0
}

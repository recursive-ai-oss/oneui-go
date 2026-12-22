package template

import (
	"sort"
	"strings"
)

// ScopeSheet returns the stylesheet text with the last compound selector of
// every style rule restricted to elements carrying the attribute attr, so a
// component's rules reach only its own elements. sheet is the result of
// ParseCSS(src).
//
// A selector or part of one written as :global(x) is left as x and is not
// scoped. A pseudo-element stays last: ".a::before" becomes
// ".a[attr]::before". Rules inside @media, @supports, @container and @layer
// are scoped; @keyframes, @font-face, @property and @counter-style are left
// alone. A rule with nested rules is written as the plain rules it stands for,
// each scoped on its resolved selector.
func ScopeSheet(src string, sheet *Sheet, attr string) string {
	type edit struct {
		from, to int
		text     string
	}
	var edits []edit
	var walk func(rs []*Rule)
	walk = func(rs []*Rule) {
		for _, r := range rs {
			switch {
			case r.At == "":
				if len(r.Rules) > 0 {
					if end := (&cssParser{src: src}).matchBlock(r.Open.Offset); end >= 0 {
						var b strings.Builder
						budget := 2 * maxNestedTotal
						flatten(&b, r, r.Prelude, attr, &budget)
						edits = append(edits, edit{r.Start.Offset, end + 1, b.String()})
					}
				} else if r.HasBlock && r.Prelude != "" {
					edits = append(edits, edit{r.PreludeO, r.PreludeO + len(r.Prelude), scopeList(r.Prelude, attr)})
				}
			case groupingAt[r.At]:
				walk(r.Rules)
			}
		}
	}
	walk(sheet.Rules)
	sort.Slice(edits, func(i, j int) bool { return edits[i].from < edits[j].from })
	var b strings.Builder
	at := 0
	for _, e := range edits {
		if e.from < at || e.to > len(src) {
			continue
		}
		b.WriteString(src[at:e.from])
		b.WriteString(e.text)
		at = e.to
	}
	b.WriteString(src[at:])
	return b.String()
}

// scopeList scopes each selector of a comma-separated list.
func scopeList(list, attr string) string {
	var out []string
	for _, part := range splitTop(list, ',') {
		out = append(out, scopeSelector(strings.TrimSpace(part), attr))
	}
	return strings.Join(out, ", ")
}

// splitTop splits s at sep outside parentheses, brackets and strings.
func splitTop(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case c == '"' || c == '\'':
			i++
			for i < len(s) && s[i] != c {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == sep && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// scopeSelector scopes one complex selector.
func scopeSelector(sel, attr string) string {
	cs := lastCompound(sel)
	head, comp := sel[:cs], sel[cs:]
	head = unwrapGlobal(head)
	if strings.Contains(comp, ":global(") {
		return head + unwrapGlobal(comp)
	}
	if comp == ":root" {
		return head + comp
	}
	return head + insertAttr(comp, attr)
}

// lastCompound returns the offset where the last compound selector starts.
func lastCompound(sel string) int {
	cs, depth, comb := 0, 0, false
	for i := 0; i < len(sel); i++ {
		c := sel[i]
		switch {
		case c == '\\':
			i++
			if comb && depth == 0 {
				cs, comb = i-1, false
			}
			continue
		case c == '"' || c == '\'':
			if comb && depth == 0 {
				cs, comb = i, false
			}
			i++
			for i < len(sel) && sel[i] != c {
				if sel[i] == '\\' {
					i++
				}
				i++
			}
			continue
		case c == '(' || c == '[':
			if comb && depth == 0 {
				cs, comb = i, false
			}
			depth++
			continue
		case c == ')' || c == ']':
			depth--
			continue
		}
		if depth > 0 {
			continue
		}
		if isSpace(c) || c == '>' || c == '+' || c == '~' {
			comb = true
		} else if comb {
			cs, comb = i, false
		}
	}
	return cs
}

// insertAttr puts [attr] at the end of a compound selector, before a pseudo-element.
func insertAttr(comp, attr string) string {
	depth := 0
	pos := len(comp)
loop:
	for i := 0; i < len(comp); i++ {
		switch c := comp[i]; {
		case c == '\\':
			i++
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == ':' && depth == 0:
			if i+1 < len(comp) && comp[i+1] == ':' {
				pos = i
				break loop
			}
			rest := strings.ToLower(comp[i+1:])
			for _, n := range []string{"before", "after", "first-line", "first-letter"} {
				if strings.HasPrefix(rest, n) && (len(rest) == len(n) || !isIdentChar(rest[len(n)])) {
					pos = i
					break loop
				}
			}
		}
	}
	return comp[:pos] + "[" + attr + "]" + comp[pos:]
}

func isIdentChar(c byte) bool {
	return c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// unwrapGlobal replaces every :global(x) with x.
func unwrapGlobal(s string) string {
	const open = ":global("
	var b strings.Builder
	for {
		i := strings.Index(s, open)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		rest := s[i+len(open):]
		depth, j := 1, 0
		for j < len(rest) && depth > 0 {
			switch rest[j] {
			case '(':
				depth++
			case ')':
				depth--
			}
			j++
		}
		if depth > 0 {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:j-1])
		s = rest[j:]
	}
}

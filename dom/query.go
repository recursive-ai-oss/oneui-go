package dom

import (
	"iter"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

const selCacheMax = 64

func (d *Document) compile(sel string) (*Selector, error) {
	if s, ok := d.selCache[sel]; ok {
		return s, nil
	}
	s, err := Compile(sel)
	if err != nil {
		return nil, err
	}
	if d.selCache == nil || len(d.selCache) >= selCacheMax {
		d.selCache = make(map[string]*Selector, 8)
	}
	d.selCache[sel] = s
	return s, nil
}

// Descendants returns the nodes below n in document order (pre-order), text
// nodes included. It must not be used while the tree changes.
func (n *Node) Descendants() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		var walk func(*Node) bool
		walk = func(x *Node) bool {
			for _, c := range x.children {
				if !yield(c) || !walk(c) {
					return false
				}
			}
			return true
		}
		walk(n)
	}
}

// Elements returns the elements of the document in document order.
func (d *Document) Elements() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for x := range d.root.Descendants() {
			if x.tag != "" && !yield(x) {
				return
			}
		}
	}
}

// QueryAll returns every element matching the selector list, in document
// order. The error is a *[SelectorError] for a bad selector.
func (d *Document) QueryAll(selector string) ([]*Node, error) {
	s, err := d.compile(selector)
	if err != nil {
		return nil, err
	}
	m := &matcher{d: d}
	var out []*Node
	for n := range d.Elements() {
		if m.matchList(s.list, n) {
			out = append(out, n)
		}
	}
	return out, nil
}

// Query returns the first element matching the selector in document order, or
// nil when none does. The error is a *[SelectorError] for a bad selector.
func (d *Document) Query(selector string) (*Node, error) {
	s, err := d.compile(selector)
	if err != nil {
		return nil, err
	}
	m := &matcher{d: d}
	for n := range d.Elements() {
		if m.matchList(s.list, n) {
			return n, nil
		}
	}
	return nil, nil
}

// Require is [Document.Query] for an element that must exist: it returns an
// error wrapping [ErrNotFound] when nothing matches.
func (d *Document) Require(selector string) (*Node, error) {
	n, err := d.Query(selector)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, &notFound{selector}
	}
	return n, nil
}

// Text returns the text content of the first element matching selector, or an
// error wrapping [ErrNotFound].
func (d *Document) Text(selector string) (string, error) {
	n, err := d.Require(selector)
	if err != nil {
		return "", err
	}
	return n.TextContent(), nil
}

// Matches reports whether n matches the selector, with :focus answered from
// this document.
func (d *Document) Matches(selector string, n *Node) (bool, error) {
	s, err := d.compile(selector)
	if err != nil {
		return false, err
	}
	return (&matcher{d: d}).matchList(s.list, n), nil
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

func escText(sb *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			sb.WriteString("&amp;")
		case '<':
			sb.WriteString("&lt;")
		case '>':
			sb.WriteString("&gt;")
		default:
			sb.WriteByte(s[i])
		}
	}
}

func escAttr(sb *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			sb.WriteString("&amp;")
		case '"':
			sb.WriteString("&quot;")
		case '<':
			sb.WriteString("&lt;")
		default:
			sb.WriteByte(s[i])
		}
	}
}

// HTML returns the canonical serialisation of the document's top-level
// nodes: class list first, then attributes, inline style properties and DOM
// properties (written as .name="value"), each group sorted by name; void
// elements have no end tag; text and attribute values are escaped. It is the
// form the OneApp conformance kit compares.
func (d *Document) HTML() string { return d.root.innerHTML(false) }

// HTML returns the canonical serialisation of n and its subtree (see
// [Document.HTML]).
func (n *Node) HTML() string {
	var sb strings.Builder
	n.write(&sb, false, 0)
	return sb.String()
}

func (n *Node) innerHTML(indent bool) string {
	var sb strings.Builder
	for _, c := range n.children {
		c.write(&sb, indent, 0)
	}
	return sb.String()
}

// IndentedHTML is [Document.HTML] with one node per line, indented two spaces
// per level, for reading in test failures.
func (d *Document) IndentedHTML() string { return d.root.innerHTML(true) }

func (n *Node) write(sb *strings.Builder, indent bool, depth int) {
	pad := func() {
		if indent {
			for i := 0; i < depth; i++ {
				sb.WriteString("  ")
			}
		}
	}
	nl := func() {
		if indent {
			sb.WriteByte('\n')
		}
	}
	pad()
	if n.tag == "" {
		escText(sb, n.data)
		nl()
		return
	}
	sb.WriteByte('<')
	sb.WriteString(n.tag)
	if len(n.classes) > 0 {
		sb.WriteString(` class="`)
		escAttr(sb, strings.Join(n.classes, " "))
		sb.WriteByte('"')
	}
	for _, a := range n.attrs.sorted() {
		sb.WriteByte(' ')
		sb.WriteString(a.k)
		sb.WriteString(`="`)
		escAttr(sb, a.v)
		sb.WriteByte('"')
	}
	if len(n.style) > 0 {
		sb.WriteString(` style="`)
		for i, s := range n.style.sorted() {
			if i > 0 {
				sb.WriteString("; ")
			}
			escAttr(sb, s.k+": "+s.v)
		}
		sb.WriteByte('"')
	}
	for _, p := range n.props.sorted() {
		sb.WriteString(" .")
		sb.WriteString(p.k)
		sb.WriteString(`="`)
		escAttr(sb, p.v)
		sb.WriteByte('"')
	}
	sb.WriteByte('>')
	if n.ns == "" && voidElements[n.tag] {
		nl()
		return
	}
	if indent && len(n.children) > 0 {
		sb.WriteByte('\n')
	}
	for _, c := range n.children {
		c.write(sb, indent, depth+1)
	}
	if indent && len(n.children) > 0 {
		pad()
	}
	sb.WriteString("</")
	sb.WriteString(n.tag)
	sb.WriteByte('>')
	nl()
}

// Replay applies change sets in order, stopping at the first error. It is how
// a second document is brought up to date from the commits of the first.
func (d *Document) Replay(commits []changeset.ChangeSet) error {
	for _, cs := range commits {
		if err := d.Apply(cs); err != nil {
			return err
		}
	}
	return nil
}

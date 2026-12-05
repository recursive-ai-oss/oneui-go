package dom

import (
	"sort"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// kv is a small ordered string map: documents hold few attributes, classes
// and style properties per node, so a slice beats a map in size and speed.
type kv struct{ k, v string }

type kvs []kv

func (m kvs) get(k string) (string, bool) {
	for i := range m {
		if m[i].k == k {
			return m[i].v, true
		}
	}
	return "", false
}

func (m *kvs) set(k, v string) {
	for i := range *m {
		if (*m)[i].k == k {
			(*m)[i].v = v
			return
		}
	}
	*m = append(*m, kv{k, v})
}

func (m *kvs) del(k string) {
	for i := range *m {
		if (*m)[i].k == k {
			*m = append((*m)[:i], (*m)[i+1:]...)
			return
		}
	}
}

func (m kvs) sorted() kvs {
	c := append(kvs(nil), m...)
	sort.Slice(c, func(i, j int) bool { return c[i].k < c[j].k })
	return c
}

// Node is an element or a text node of a [Document]. Nodes belong to their
// document and are read through methods; only [Document.Apply] and the
// document's own test-driving methods change them. A Node must be used from
// one goroutine at a time, together with its document.
type Node struct {
	id       changeset.NodeID
	tag      string // "" for a text node
	ns       string // "" for an HTML element
	data     string // text node data
	parent   *Node
	children []*Node
	classes  []string
	attrs    kvs
	style    kvs
	props    kvs
	listen   []string
	box      *changeset.Rect
	metrics  *changeset.ScrollMetrics
	scrollL  float64
	scrollT  float64
}

// ID returns the node's id. The root container has id [changeset.Root].
func (n *Node) ID() changeset.NodeID { return n.id }

// IsElement reports whether n is an element (the root container counts as one).
func (n *Node) IsElement() bool { return n.tag != "" }

// Tag returns the element's tag name: lower case for HTML elements, as written
// for SVG ones. It is empty for a text node.
func (n *Node) Tag() string { return n.tag }

// Namespace returns the element's namespace URI, or "" for a text node.
func (n *Node) Namespace() string {
	if n.tag == "" {
		return ""
	}
	if n.ns == "" {
		return changeset.HTMLNamespace
	}
	return n.ns
}

// IsSVG reports whether n is an element in the SVG namespace.
func (n *Node) IsSVG() bool { return n.ns == changeset.SVGNamespace }

// Parent returns the parent node, or nil for the root container and for a
// detached node.
func (n *Node) Parent() *Node { return n.parent }

// Children returns the child nodes in order. The slice is the node's own: do
// not modify it, and do not keep it across a change to the document.
func (n *Node) Children() []*Node { return n.children }

// Text returns the data of a text node ("" for an element).
func (n *Node) Text() string { return n.data }

// TextContent returns the concatenated data of the node's text descendants
// (Node.textContent); for a text node, its data.
func (n *Node) TextContent() string {
	if n.tag == "" {
		return n.data
	}
	var sb strings.Builder
	n.appendText(&sb)
	return sb.String()
}

func (n *Node) appendText(sb *strings.Builder) {
	for _, c := range n.children {
		if c.tag == "" {
			sb.WriteString(c.data)
		} else {
			c.appendText(sb)
		}
	}
}

// Classes returns a copy of the class list in order.
func (n *Node) Classes() []string { return append([]string(nil), n.classes...) }

// HasClass reports whether the class list holds class.
func (n *Node) HasClass(class string) bool {
	for _, c := range n.classes {
		if c == class {
			return true
		}
	}
	return false
}

// Attr returns an attribute's value. "class" is answered from the class list
// (joined with single spaces) and reported present only when the list is not
// empty.
func (n *Node) Attr(name string) (string, bool) {
	if name == "class" {
		return strings.Join(n.classes, " "), len(n.classes) > 0
	}
	return n.attrs.get(name)
}

// Attributes returns the attributes other than class, sorted by name.
func (n *Node) Attributes() map[string]string {
	m := make(map[string]string, len(n.attrs))
	for _, a := range n.attrs {
		m[a.k] = a.v
	}
	return m
}

// Style returns the inline style properties as a map.
func (n *Node) Style() map[string]string {
	m := make(map[string]string, len(n.style))
	for _, a := range n.style {
		m[a.k] = a.v
	}
	return m
}

// StyleProperty returns one inline style property.
func (n *Node) StyleProperty(name string) (string, bool) { return n.style.get(name) }

// Property returns a DOM property set through [changeset.SetProperty]
// ("value", "checked"), as text.
func (n *Node) Property(name string) (string, bool) { return n.props.get(name) }

// Properties returns every DOM property as a map.
func (n *Node) Properties() map[string]string {
	m := make(map[string]string, len(n.props))
	for _, a := range n.props {
		m[a.k] = a.v
	}
	return m
}

// Listens reports whether a listener of DOM event type typ was added to n.
func (n *Node) Listens(typ string) bool {
	for _, t := range n.listen {
		if t == typ {
			return true
		}
	}
	return false
}

// Path returns the child index at each level from the root container down to
// n, or ok false when n is not in the document tree.
func (n *Node) Path() (path []int, ok bool) {
	x := n
	for x.parent != nil {
		p := x.parent
		idx := -1
		for i, c := range p.children {
			if c == x {
				idx = i
				break
			}
		}
		path = append(path, idx)
		x = p
	}
	if x.id != changeset.Root {
		return nil, false
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, true
}

// Contains is Node.contains: n is x or an ancestor of x.
func (n *Node) Contains(x *Node) bool {
	for ; x != nil; x = x.parent {
		if x == n {
			return true
		}
	}
	return false
}

func (n *Node) addListener(t string) {
	if !n.Listens(t) {
		n.listen = append(n.listen, t)
	}
}

func (n *Node) removeListener(t string) {
	for i, x := range n.listen {
		if x == t {
			n.listen = append(n.listen[:i], n.listen[i+1:]...)
			return
		}
	}
}

func (n *Node) indexInParent() int {
	if n.parent == nil {
		return -1
	}
	for i, c := range n.parent.children {
		if c == n {
			return i
		}
	}
	return -1
}

// elementChildren returns the element children, for structural selectors.
func (n *Node) elementChildren() []*Node {
	out := make([]*Node, 0, len(n.children))
	for _, c := range n.children {
		if c.tag != "" {
			out = append(out, c)
		}
	}
	return out
}

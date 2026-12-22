package dom

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"recursiveai.org/go/oneui/changeset"
)

// Errors reported by the document's query and test-driving methods.
var (
	// ErrNotFound is wrapped by the error of a method that needs an element
	// and found none for its selector.
	ErrNotFound = errors.New("dom: no element matches")
	// ErrSelector is wrapped by every selector syntax error.
	ErrSelector = errors.New("dom: invalid selector")
)

// Document is a reference document. The zero value is not usable; call [New].
type Document struct {
	root   *Node
	nodes  nodeMap
	slab   []Node
	maxID  changeset.NodeID
	seq    uint64
	sheets []sheet

	commits []changeset.ChangeSet

	dispatcher changeset.Dispatcher
	active     *Node
	events     []queued // raised during Apply, delivered when it ends
	flushing   bool

	window, document map[string]bool // the types listened for on the two global targets

	viewport changeset.Size
	resolver func(*Node) (changeset.Rect, bool)

	selCache map[string]*Selector

	fullscreen, pip *Node
	modals          []modalEntry // open modal dialogs, the topmost last
	popovers        []*Node      // showing popovers, in the order shown

	maxCommits int
}

type sheet struct{ key, css string }

type queued struct {
	node *Node
	ev   changeset.Event
	// path, when set, is the way of an event at a node that has been
	// removed: the nodes it was under, itself first.
	path []*Node
}

// Option configures [New].
type Option func(*Document)

// WithMaxCommits bounds the change sets the document records for
// [Document.Commits]; older ones are dropped first. Zero or less records none.
// The default is 4096.
func WithMaxCommits(n int) Option { return func(d *Document) { d.maxCommits = n } }

// New returns an empty document holding only the root container.
func New(opts ...Option) *Document {
	d := &Document{maxCommits: 4096}
	for _, o := range opts {
		o(d)
	}
	d.root = &Node{id: changeset.Root, tag: "#root", doc: d}
	d.nodes.put(changeset.Root, d.root)
	d.maxID = changeset.Root
	return d
}

// SetDispatcher sets where events go: a component context. With none, events
// are dropped after the document's own default actions.
func (d *Document) SetDispatcher(x changeset.Dispatcher) { d.dispatcher = x }

// Root returns the root container (id 1), the parent of top-level components.
// Its Tag is "#root".
func (d *Document) Root() *Node { return d.root }

// Node returns the node with the given id, or nil.
func (d *Document) Node(id changeset.NodeID) *Node { return d.nodes.get(id) }

// NodeAt returns the node at a path of child indexes from the root, or nil.
func (d *Document) NodeAt(path []int) *Node {
	n := d.root
	for _, i := range path {
		if i < 0 || i >= len(n.children) {
			return nil
		}
		n = n.children[i]
	}
	return n
}

// Len returns the number of nodes, the root included.
func (d *Document) Len() int { return d.nodes.len() }

// StyleSheets returns the CSS text of every style sheet added, in order of
// addition.
func (d *Document) StyleSheets() []string {
	out := make([]string, len(d.sheets))
	for i, s := range d.sheets {
		out[i] = s.css
	}
	return out
}

// Commits returns a copy of every change set applied since the document was
// created or [Document.ClearCommits] was last called (at most the [WithMaxCommits] limit).
func (d *Document) Commits() []changeset.ChangeSet {
	return append([]changeset.ChangeSet(nil), d.commits...)
}

// ClearCommits forgets the recorded change sets. The sequence the document
// expects next is not reset.
func (d *Document) ClearCommits() { d.commits = nil }

func (d *Document) fail(cs changeset.ChangeSet, i int, format string, a ...any) error {
	e := &changeset.Error{Sequence: cs.Sequence, Index: i, Msg: fmt.Sprintf(format, a...)}
	if i >= 0 && i < len(cs.Changes) {
		e.Kind = cs.Changes[i].Kind
	}
	return e
}

func (d *Document) get(cs changeset.ChangeSet, i int, id changeset.NodeID) (*Node, error) {
	n := d.nodes.get(id)
	if n == nil {
		return nil, d.fail(cs, i, "unknown node %d", id)
	}
	return n, nil
}

// Apply applies a change set. It checks the protocol: the version is 1 to 6,
// the sequence is the one after the last applied, created ids increase and are
// never reused, nodes named exist, Insert takes a detached node and Move an
// attached one, there are no cycles, and text nodes have no children. On a
// violation Apply returns a *[changeset.Error] (wrapping
// [changeset.ErrChangeSet]) and the changes before the offending one stay
// applied: this reference document does not roll back.
//
// Events the set causes (focus moves) are delivered to the dispatcher after
// the set has been applied, before Apply returns.
func (d *Document) Apply(cs changeset.ChangeSet) error {
	if cs.Version < 1 || cs.Version > changeset.VersionTopLayer {
		return d.fail(cs, -1, "version %d is not 1 to %d", cs.Version, changeset.VersionTopLayer)
	}
	if cs.Sequence != d.seq+1 {
		return d.fail(cs, -1, "sequence %d, expected %d", cs.Sequence, d.seq+1)
	}
	d.seq++
	var focus []*Node
	var err error
	for i := range cs.Changes {
		if err = d.applyOne(cs, i, &focus); err != nil {
			break
		}
	}
	if d.maxCommits > 0 {
		cp := changeset.ChangeSet{Version: cs.Version, Sequence: cs.Sequence, Changes: append([]changeset.Change(nil), cs.Changes...)}
		if len(d.commits) >= d.maxCommits {
			d.commits = append(d.commits[:0], d.commits[len(d.commits)-d.maxCommits+1:]...)
		}
		d.commits = append(d.commits, cp)
	}
	if err == nil {
		for _, n := range focus {
			if n.isDialog() {
				d.dialogFocus(n)
			} else {
				d.focusNode(n)
			}
		}
	}
	d.flushEvents()
	return err
}

func (d *Document) applyOne(cs changeset.ChangeSet, i int, focus *[]*Node) error {
	c := cs.Changes[i]
	if c.Kind.MinVersion() > cs.Version {
		return d.fail(cs, i, "%s needs version %d", c.Kind, c.Kind.MinVersion())
	}
	switch c.Kind {
	case changeset.CreateElement, changeset.CreateText, changeset.CreateElementNS:
		if c.Node <= d.maxID {
			return d.fail(cs, i, "id %d reused or out of order (last %d)", c.Node, d.maxID)
		}
		// Nodes come from small slabs: a mount creates thousands, and one
		// allocation per 32 is cheaper than one each.
		if len(d.slab) == 0 {
			d.slab = make([]Node, 32)
		}
		n := &d.slab[0]
		d.slab = d.slab[1:]
		n.id, n.doc = c.Node, d
		switch c.Kind {
		case changeset.CreateText:
			n.data = c.Value
		case changeset.CreateElement:
			if c.Name == "" || !isLower(c.Name) {
				return d.fail(cs, i, "an element's tag must be non-empty and lower case, got %q", c.Name)
			}
			n.tag = c.Name
		default:
			if c.Value != changeset.SVGNamespace {
				return d.fail(cs, i, "unsupported namespace %q", c.Value)
			}
			if c.Name == "" {
				return d.fail(cs, i, "an element needs a name")
			}
			n.tag, n.ns = c.Name, c.Value
		}
		d.maxID = c.Node
		d.nodes.put(c.Node, n)
	case changeset.Insert, changeset.Move:
		return d.insert(cs, i, c)
	case changeset.Remove:
		n, err := d.get(cs, i, c.Node)
		if err != nil {
			return err
		}
		if n == d.root {
			return d.fail(cs, i, "the root container cannot be removed")
		}
		if a := d.active; a != nil && n.Contains(a) && d.attached(n) {
			d.focusRemoved(a)
		}
		if n.parent != nil {
			d.detach(n)
		}
		d.drop(n)
	case changeset.SetAttribute, changeset.RemoveAttribute, changeset.SetText, changeset.AddClass, changeset.RemoveClass,
		changeset.SetStyle, changeset.RemoveStyle, changeset.SetProperty, changeset.AddListener, changeset.RemoveListener:
		if c.Node >= changeset.DocumentNode && (c.Kind == changeset.AddListener || c.Kind == changeset.RemoveListener) {
			if cs.Version < changeset.VersionGlobal {
				return d.fail(cs, i, "a window or document listener needs version %d", changeset.VersionGlobal)
			}
			d.listenGlobal(c.Node, c.Name, c.Kind == changeset.AddListener)
			return nil
		}
		n, err := d.get(cs, i, c.Node)
		if err != nil {
			return err
		}
		return d.write(cs, i, n, c)
	case changeset.AddStyleSheet:
		for _, s := range d.sheets {
			if s.key == c.Name {
				return nil
			}
		}
		d.sheets = append(d.sheets, sheet{c.Name, c.Value})
	case changeset.Focus:
		n, err := d.get(cs, i, c.Node)
		if err != nil {
			return err
		}
		*focus = append(*focus, n)
	case changeset.ScrollIntoView, changeset.ScrollTo, changeset.ScrollBy:
		n, err := d.get(cs, i, c.Node)
		if err != nil {
			return err
		}
		d.scroll(n, c)
	case changeset.ShowModal, changeset.ShowDialog, changeset.CloseDialog, changeset.ShowPopover,
		changeset.HidePopover, changeset.TogglePopover, changeset.RequestFullscreen:
		n, err := d.get(cs, i, c.Node)
		if err != nil {
			return err
		}
		if n.tag == "" {
			return d.fail(cs, i, "node %d is not an element", c.Node)
		}
		switch c.Kind {
		case changeset.ShowModal, changeset.ShowDialog:
			d.openDialog(n, c.Kind == changeset.ShowModal, focus)
		case changeset.CloseDialog:
			if err := c.CheckValue(); err != nil {
				return d.fail(cs, i, "%v", err)
			}
			d.closeDialog(n, c)
		case changeset.ShowPopover:
			d.setPopover(n, true)
		case changeset.HidePopover:
			d.setPopover(n, false)
		case changeset.TogglePopover:
			open := !n.popoverOpen
			if c.Value != "" {
				open = c.Value == "true"
			}
			d.setPopover(n, open)
		default:
			d.requestFullscreen(n)
		}
	case changeset.ExitFullscreen:
		d.exitFullscreen()
	default:
		return d.fail(cs, i, "unknown kind %d", c.Kind)
	}
	return nil
}

func (d *Document) insert(cs changeset.ChangeSet, i int, c changeset.Change) error {
	parent, err := d.get(cs, i, c.Node)
	if err != nil {
		return err
	}
	child, err := d.get(cs, i, c.Other)
	if err != nil {
		return err
	}
	if parent.tag == "" {
		return d.fail(cs, i, "node %d is text and cannot have children", c.Node)
	}
	if child == d.root {
		return d.fail(cs, i, "the root container cannot be moved")
	}
	if c.Kind == changeset.Insert && child.parent != nil {
		return d.fail(cs, i, "node %d is already in the tree (use Move)", c.Other)
	}
	if c.Kind == changeset.Move && child.parent == nil {
		return d.fail(cs, i, "node %d is detached (use Insert)", c.Other)
	}
	if child.Contains(parent) {
		return d.fail(cs, i, "node %d cannot contain itself", c.Other)
	}
	var ref *Node
	if c.Before != 0 {
		if ref, err = d.get(cs, i, c.Before); err != nil {
			return err
		}
		if ref.parent != parent {
			return d.fail(cs, i, "node %d is not a child of %d", c.Before, c.Node)
		}
		if ref == child {
			return d.fail(cs, i, "node %d cannot be inserted before itself", c.Other)
		}
	}
	if child.parent != nil {
		d.detach(child)
	}
	if ref == nil {
		parent.children = append(parent.children, child)
	} else {
		at := ref.indexInParent()
		parent.children = append(parent.children, nil)
		copy(parent.children[at+1:], parent.children[at:])
		parent.children[at] = child
	}
	child.parent = parent
	return nil
}

func (d *Document) write(cs changeset.ChangeSet, i int, n *Node, c changeset.Change) error {
	if c.Kind == changeset.SetAttribute || c.Kind == changeset.RemoveAttribute {
		defer d.attributeChanged(n, c.Name, popoverState(n))
	}
	switch c.Kind {
	case changeset.SetAttribute:
		if c.Name == "class" {
			n.classes = splitSpace(c.Value)
		} else {
			n.attrs.set(c.Name, c.Value)
		}
	case changeset.RemoveAttribute:
		if c.Name == "class" {
			n.classes = nil
		}
		n.attrs.del(c.Name)
	case changeset.SetText:
		if n.tag != "" {
			return d.fail(cs, i, "SetText on element %d", n.id)
		}
		n.data = c.Value
	case changeset.AddClass:
		if !n.HasClass(c.Name) {
			n.classes = append(n.classes, c.Name)
		}
	case changeset.RemoveClass:
		for j, x := range n.classes {
			if x == c.Name {
				n.classes = append(n.classes[:j], n.classes[j+1:]...)
				break
			}
		}
	case changeset.SetStyle:
		n.style.set(c.Name, c.Value)
	case changeset.RemoveStyle:
		n.style.del(c.Name)
	case changeset.SetProperty:
		if c.ValueKind != changeset.ValueNone && (cs.Version < changeset.VersionTyped || !c.ValueKind.Valid()) {
			return d.fail(cs, i, "value kind %s needs version %d", c.ValueKind, changeset.VersionTyped)
		}
		if err := c.CheckValue(); err != nil {
			return d.fail(cs, i, "%v", err)
		}
		n.props.set(c.Name, c.Value)
	case changeset.AddListener:
		n.addListener(c.Name)
	case changeset.RemoveListener:
		n.removeListener(c.Name)
	}
	return nil
}

func (d *Document) detach(n *Node) {
	p := n.parent
	at := n.indexInParent()
	p.children = append(p.children[:at], p.children[at+1:]...)
	n.parent = nil
}

func (d *Document) drop(n *Node) {
	// Iterative, so a very deep subtree cannot exhaust the stack.
	stack := []*Node{n}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		stack = append(stack, x.children...)
		if d.active == x {
			d.active = nil
		}
		d.forget(x)
		d.nodes.del(x.id)
	}
}

func isLower(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return false
		}
	}
	return true
}

func splitSpace(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		sp := i == len(s) || s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f'
		if sp {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

// parseNum parses a CSS-pixel decimal; a non-finite or unparsable value is 0,
// as CSSOM View's ScrollToOptions normalisation does.
func parseNum(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

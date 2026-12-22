package dom

import (
	"fmt"
	"math"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// SetViewport sets what [Document.ViewportSize] answers (innerWidth and
// innerHeight, CSS px). The default is 0 by 0: the reference document has no
// layout engine, so tests choose the geometry.
func (d *Document) SetViewport(w, h float64) { d.viewport = changeset.Size{W: w, H: h} }

// ViewportSize implements [changeset.Queries].
func (d *Document) ViewportSize() changeset.Size { return d.viewport }

// SetBox gives the first element matching selector a border box in viewport
// coordinates. It returns an error wrapping [ErrNotFound] when nothing matches
// and one wrapping [ErrSelector] for a bad selector.
func (d *Document) SetBox(selector string, r changeset.Rect) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	n.box = &r
	return nil
}

// SetBox is [Document.SetBox] for a node already in hand.
func (n *Node) SetBox(r changeset.Rect) { n.box = &r }

// SetBoxResolver sets a function that answers boxes for elements that no
// SetBox call named, for tests that move things. Nil removes it.
func (d *Document) SetBoxResolver(f func(*Node) (changeset.Rect, bool)) { d.resolver = f }

// SetScrollMetrics sets the scroll offsets and extents of the first element
// matching selector. Errors as for [Document.SetBox].
func (d *Document) SetScrollMetrics(selector string, m changeset.ScrollMetrics) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	n.metrics = &m
	return nil
}

// BoundingClientRect implements [changeset.Queries]: the border box the test
// set for n, or the resolver's, for an attached element that is not
// display: none. Anything else has no box.
func (d *Document) BoundingClientRect(id changeset.NodeID) (changeset.Rect, bool) {
	n := d.nodes.get(id)
	if n == nil || n.tag == "" || !d.attached(n) || d.displayNone(n) {
		return changeset.Rect{}, false
	}
	if n.box != nil {
		return *n.box, true
	}
	if d.resolver != nil {
		return d.resolver(n)
	}
	return changeset.Rect{}, false
}

// ScrollMetrics implements [changeset.Queries].
func (d *Document) ScrollMetrics(id changeset.NodeID) (changeset.ScrollMetrics, bool) {
	n := d.nodes.get(id)
	if n == nil || n.metrics == nil || !d.attached(n) {
		return changeset.ScrollMetrics{}, false
	}
	return *n.metrics, true
}

// Contains implements [changeset.Queries] (Node.contains, inclusive).
func (d *Document) Contains(ancestor, id changeset.NodeID) bool {
	a, n := d.nodes.get(ancestor), d.nodes.get(id)
	return a != nil && n != nil && a.Contains(n)
}

// IsInert implements [changeset.Queries].
func (d *Document) IsInert(id changeset.NodeID) bool {
	n := d.nodes.get(id)
	return n != nil && d.inertNode(n)
}

func (d *Document) attached(n *Node) bool {
	for n.parent != nil {
		n = n.parent
	}
	return n == d.root
}

func (d *Document) displayNone(n *Node) bool {
	for x := n; x != nil && x != d.root; x = x.parent {
		if v, ok := x.style.get("display"); ok && strings.TrimSpace(v) == "none" {
			return true
		}
	}
	return false
}

func inert(n *Node) bool {
	for x := n; x != nil; x = x.parent {
		if _, ok := x.attrs.get("inert"); ok {
			return true
		}
	}
	return false
}

// isScrollContainer: the reference document treats inline overflow of auto,
// scroll or hidden as a container, since hidden boxes scroll programmatically
// (CSS Overflow 3).
func isScrollContainer(n *Node) bool {
	for _, p := range []string{"overflow", "overflow-x", "overflow-y"} {
		if v, ok := n.style.get(p); ok {
			switch strings.TrimSpace(v) {
			case "auto", "scroll", "hidden":
				return true
			}
		}
	}
	return false
}

// scroll applies a scroll change. A container whose offsets moved gets a scroll event once the
// commit is applied (CSSOM View, "scroll an element": the event is fired at the element when its
// position changed).
func (d *Document) scroll(n *Node, c changeset.Change) {
	switch c.Kind {
	case changeset.ScrollTo, changeset.ScrollBy:
		// Smooth scrolling jumps here, as the document has no animation.
		if !isScrollContainer(n) || n.metrics == nil {
			return
		}
		m := n.metrics
		l0, t0 := m.ScrollLeft, m.ScrollTop
		defer func() {
			if m.ScrollLeft != l0 || m.ScrollTop != t0 {
				d.emit(n, changeset.Event{Type: "scroll"})
			}
		}()
		if c.Kind == changeset.ScrollTo {
			if c.Name != "" {
				m.ScrollLeft = clampScroll(parseNum(c.Name), m.ScrollWidth, m.ClientWidth)
			}
			if c.Value != "" {
				m.ScrollTop = clampScroll(parseNum(c.Value), m.ScrollHeight, m.ClientHeight)
			}
		} else {
			m.ScrollLeft = clampScroll(m.ScrollLeft+parseNum(c.Name), m.ScrollWidth, m.ClientWidth)
			m.ScrollTop = clampScroll(m.ScrollTop+parseNum(c.Value), m.ScrollHeight, m.ClientHeight)
		}
	case changeset.ScrollIntoView:
		e, ok := d.BoundingClientRect(n.id)
		if !ok {
			return
		}
		block, inline := c.Name, c.Value
		for p := n.parent; p != nil && p != d.root; p = p.parent {
			if !isScrollContainer(p) || p.metrics == nil {
				continue
			}
			box, ok := d.BoundingClientRect(p.id)
			if !ok {
				continue
			}
			m := p.metrics
			dx := alignDelta(inline, e.X, e.W, box.X, box.W)
			dy := alignDelta(block, e.Y, e.H, box.Y, box.H)
			nl := clampScroll(m.ScrollLeft+dx, m.ScrollWidth, m.ClientWidth)
			nt := clampScroll(m.ScrollTop+dy, m.ScrollHeight, m.ClientHeight)
			// The next container up sees the element where this scroll left it.
			e.X -= nl - m.ScrollLeft
			e.Y -= nt - m.ScrollTop
			if nl != m.ScrollLeft || nt != m.ScrollTop {
				m.ScrollLeft, m.ScrollTop = nl, nt
				d.emit(p, changeset.Event{Type: "scroll"})
			}
		}
	}
}

func clampScroll(v, extent, client float64) float64 {
	max := extent - client
	if max < 0 {
		max = 0
	}
	return math.Max(0, math.Min(v, max))
}

// alignDelta is the scroll needed along one axis to align the element's edges
// (start, size) with the container's visible box (cstart, csize); CSSOM View,
// "scroll an element into view".
func alignDelta(align string, start, size, cstart, csize float64) float64 {
	end, cend := start+size, cstart+csize
	switch align {
	case "start":
		return start - cstart
	case "end":
		return end - cend
	case "center":
		return (start + size/2) - (cstart + csize/2)
	default: // nearest
		if (start >= cstart && end <= cend) || (start < cstart && end > cend) {
			return 0
		}
		if (start < cstart && size < csize) || (end > cend && size > csize) {
			return start - cstart
		}
		return end - cend
	}
}

func (e *notFound) Error() string { return fmt.Sprintf("dom: no element matches %q", e.selector) }

func (e *notFound) Unwrap() error { return ErrNotFound }

type notFound struct{ selector string }

// inertNode reports whether n is inert: it or an ancestor says so, or a modal
// dialog is open and n is outside it.
func (d *Document) inertNode(n *Node) bool {
	if inert(n) {
		return true
	}
	if len(d.modals) == 0 {
		return false
	}
	m := d.modalTop()
	return m != nil && !m.Contains(n)
}

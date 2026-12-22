package dom

import (
	"slices"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// This file models the top layer: dialogs (HTML, the dialog element), popovers
// (HTML, the popover attribute) and fullscreen (Fullscreen API). Nothing is
// drawn, so there is no backdrop, no light dismiss and no popovertarget.

// IsModal reports whether n is a dialog shown with showModal and still open.
func (n *Node) IsModal() bool {
	_, open := n.attrs.get("open")
	return n.modal && open
}

// IsPopoverOpen reports whether n is a showing popover.
func (n *Node) IsPopoverOpen() bool { return n.popoverOpen }

// FullscreenElement returns the fullscreen element, or nil.
func (d *Document) FullscreenElement() *Node { return d.fullscreen }

func (n *Node) isDialog() bool { return n.tag == "dialog" && n.ns == "" }

// popoverState is the state of the popover attribute: an unknown value is
// manual, and an empty one auto.
func popoverState(n *Node) string {
	v, ok := n.attrs.get("popover")
	if !ok || n.ns != "" {
		return ""
	}
	switch v = strings.ToLower(v); v {
	case "", "auto":
		return "auto"
	case "hint":
		return "hint"
	}
	return "manual"
}

// ElementState implements [changeset.ElementStates].
func (d *Document) ElementState(id changeset.NodeID) (changeset.ElementState, bool) {
	n := d.nodes.get(id)
	if n == nil || n.tag == "" {
		return changeset.ElementState{}, false
	}
	_, open := n.attrs.get("open")
	rv, _ := n.props.get("returnValue")
	return changeset.ElementState{
		Connected:   d.attached(n),
		IsDialog:    n.isDialog(),
		DialogOpen:  n.isDialog() && open,
		Modal:       n.IsModal(),
		Popover:     popoverState(n),
		PopoverOpen: n.popoverOpen,
		ReturnValue: rv,
		Fullscreen:  d.fullscreen == n,
	}, true
}

// modalTop returns the topmost modal dialog in the document, or nil.
func (d *Document) modalTop() *Node {
	for i := len(d.modals) - 1; i >= 0; i-- {
		if m := d.modals[i].dialog; m.IsModal() && d.nodes.get(m.id) == m && d.attached(m) {
			return m
		}
	}
	return nil
}

type modalEntry struct{ dialog, before *Node }

// openDialog carries out show or showModal.
func (d *Document) openDialog(n *Node, modal bool, focus *[]*Node) {
	if !n.isDialog() {
		return
	}
	if _, open := n.attrs.get("open"); open {
		return
	}
	before := d.active
	n.attrs.set("open", "")
	if modal {
		if !d.attached(n) {
			return
		}
		n.modal = true
		d.modals = append(d.modals, modalEntry{n, before})
	}
	// The dialog focusing steps: the autofocus or first focusable descendant,
	// else the dialog itself.
	*focus = append(*focus, n)
}

// dialogFocus is where focus goes when dialog n has been shown.
func (d *Document) dialogFocus(n *Node) {
	var first *Node
	for x := range n.Descendants() {
		if x.tag == "" || !d.IsFocusable(x) {
			continue
		}
		if _, auto := x.attrs.get("autofocus"); auto {
			first = x
			break
		}
		if first == nil {
			first = x
		}
	}
	if first != nil {
		d.focusNode(first)
	} else if d.active != nil && !n.Contains(d.active) {
		d.blurNode(d.active)
	}
}

func (d *Document) closeDialog(n *Node, c changeset.Change) {
	_, open := n.attrs.get("open")
	if !n.isDialog() || !open {
		return
	}
	wasModal := n.modal
	n.attrs.del("open")
	n.modal = false
	if c.ValueKind == changeset.ValueText {
		n.props.set("returnValue", c.Value)
	}
	if i := slices.IndexFunc(d.modals, func(m modalEntry) bool { return m.dialog == n }); i >= 0 {
		before := d.modals[i].before
		d.modals = slices.Delete(d.modals, i, i+1)
		if wasModal && before != nil && d.nodes.get(before.id) == before {
			d.focusNode(before)
		}
	}
	if d.active != nil && n.Contains(d.active) {
		d.blurNode(d.active)
	}
	d.emit(n, changeset.Event{Type: "close"})
}

// setPopover shows or hides a popover, raising beforetoggle and toggle. A
// shown auto popover hides the other auto popovers that do not contain it.
func (d *Document) setPopover(n *Node, open bool) {
	if popoverState(n) == "" && open || n.popoverOpen == open || open && !d.attached(n) {
		return
	}
	d.emit(n, changeset.Event{Type: "beforetoggle"})
	if open && popoverState(n) == "auto" {
		for _, o := range slices.Clone(d.popovers) {
			if popoverState(o) == "auto" && !o.Contains(n) {
				d.setPopover(o, false)
			}
		}
	}
	n.popoverOpen = open
	if open {
		d.popovers = append(d.popovers, n)
	} else if i := slices.Index(d.popovers, n); i >= 0 {
		d.popovers = slices.Delete(d.popovers, i, i+1)
	}
	d.emit(n, changeset.Event{Type: "toggle"})
}

func (d *Document) requestFullscreen(n *Node) {
	if !d.attached(n) || n.tag == "" {
		d.emit(n, changeset.Event{Type: "fullscreenerror"})
		return
	}
	if d.fullscreen != n {
		d.fullscreen = n
		d.emit(n, changeset.Event{Type: "fullscreenchange"})
	}
}

func (d *Document) exitFullscreen() {
	if n := d.fullscreen; n != nil {
		d.fullscreen = nil
		d.emit(n, changeset.Event{Type: "fullscreenchange"})
	}
}

// forget drops what the document tracks about a node that is destroyed.
func (d *Document) forget(n *Node) {
	if d.fullscreen == n {
		d.fullscreen = nil
	}
	if d.pip == n {
		d.pip = nil
	}
	if n.popoverOpen {
		if i := slices.Index(d.popovers, n); i >= 0 {
			d.popovers = slices.Delete(d.popovers, i, i+1)
		}
	}
	if n.modal {
		d.modals = slices.DeleteFunc(d.modals, func(m modalEntry) bool { return m.dialog == n })
	}
}

// attributeChanged keeps the top layer in step with the open and popover
// attributes.
func (d *Document) attributeChanged(n *Node, name, popoverBefore string) {
	switch name {
	case "open":
		if _, open := n.attrs.get("open"); !open && n.modal {
			n.modal = false
			d.modals = slices.DeleteFunc(d.modals, func(m modalEntry) bool { return m.dialog == n })
		}
	case "popover":
		if n.popoverOpen && popoverState(n) != popoverBefore {
			d.setPopover(n, false)
		}
	}
}

package dom

import "recursiveai.org/go/oneui/changeset"

// WindowListens reports whether a component listens for events of type typ on
// the window.
func (d *Document) WindowListens(typ string) bool { return d.window[typ] }

// DocumentListens reports whether a component listens for events of type typ
// on the document.
func (d *Document) DocumentListens(typ string) bool { return d.document[typ] }

// RaiseOnWindow raises ev at the window, as a resize or a key pressed with
// nothing focused would, and reports whether a listener prevented its default
// action.
func (d *Document) RaiseOnWindow(ev changeset.Event) (prevented bool) {
	d.inBatch(func() {
		d.flushEvents()
		ev.Target = changeset.WindowNode
		d.global(changeset.WindowNode, &ev)
	})
	return ev.DefaultPrevented()
}

// RaiseOnDocument raises ev at the document; a type that bubbles reaches the
// window's listeners too. It reports whether a listener prevented the default
// action.
func (d *Document) RaiseOnDocument(ev changeset.Event) (prevented bool) {
	d.inBatch(func() {
		d.flushEvents()
		ev.Target = changeset.DocumentNode
		d.global(changeset.DocumentNode, &ev)
		// visibilitychange is the one type of the two that bubbles to the window by name (Page Visibility).
		if !ev.PropagationStopped() && ev.Bubbles() && ev.Type != "selectionchange" { // at the document it does not (Selection API)
			d.global(changeset.WindowNode, &ev)
		}
	})
	return ev.DefaultPrevented()
}

// global delivers ev to the listeners of one of the two global targets.
func (d *Document) global(id changeset.NodeID, ev *changeset.Event) {
	m := d.window
	if id == changeset.DocumentNode {
		m = d.document
	}
	if d.dispatcher != nil && m[ev.Type] {
		ev.CurrentTarget = id
		d.dispatcher.Dispatch(id, ev)
	}
}

func (d *Document) listenGlobal(id changeset.NodeID, typ string, on bool) {
	m := &d.window
	if id == changeset.DocumentNode {
		m = &d.document
	}
	if *m == nil {
		*m = map[string]bool{}
	}
	if on {
		(*m)[typ] = true
	} else {
		delete(*m, typ)
	}
}

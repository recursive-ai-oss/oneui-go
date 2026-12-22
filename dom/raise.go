package dom

import (
	"slices"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// The methods of this file do what a user does with a pointer, the clipboard,
// an input method or a finger, raising the events in the order a browser does.
// Events of any other shape are raised with [Document.Dispatch].

// Wheel raises a wheel event at the first element matching selector and
// reports whether a listener prevented the scroll.
func (d *Document) Wheel(selector string, dx, dy float64, mode changeset.DeltaMode, mods changeset.Modifiers) (bool, error) {
	return d.Dispatch(selector, changeset.Event{Type: "wheel", DeltaX: dx, DeltaY: dy, DeltaMode: mode, Modifiers: mods})
}

// Touch raises a touch event of type typ ("touchstart", "touchmove",
// "touchend" or "touchcancel") at the first element matching selector with the
// changed points. A point's Target is that element.
func (d *Document) Touch(selector, typ string, changed ...changeset.TouchPoint) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	changed = slices.Clone(changed)
	for i := range changed {
		changed[i].Target = n.id
	}
	lists := &changeset.TouchLists{ChangedTouches: changed}
	if typ == "touchstart" || typ == "touchmove" {
		lists.Touches, lists.TargetTouches = changed, changed
	}
	d.fire(n, changeset.Event{Type: typ, TouchLists: lists})
	return nil
}

// SelectionChange raises selectionchange at the first element matching
// selector, as a text control does when its selection moves.
func (d *Document) SelectionChange(selector string) error {
	_, err := d.Dispatch(selector, changeset.Event{Type: "selectionchange"})
	return err
}

// editable reports whether typing or pasting changes n's value.
func editable(n *Node) bool {
	if isDisabled(n) {
		return false
	}
	if _, ro := n.attrs.get("readonly"); ro {
		return false
	}
	switch n.tag {
	case "textarea":
		return true
	case "input":
		t, _ := n.attrs.get("type")
		switch strings.ToLower(t) {
		case "checkbox", "radio", "button", "submit", "reset", "image", "file", "hidden", "range", "color":
			return false
		}
		return true
	}
	return false
}

// edit changes the value of a text control the way a user does: beforeinput,
// which may refuse, then the new value and input.
func (d *Document) edit(n *Node, value, inputType, data string, dt *changeset.DataTransfer) bool {
	if d.fire(n, changeset.Event{Type: "beforeinput", InputType: inputType, Data: data, DataTransfer: dt}) {
		return false
	}
	n.props.set("value", value)
	d.fire(n, changeset.Event{Type: "input", InputType: inputType, Data: data, DataTransfer: dt, Value: value})
	return true
}

// Paste pastes text, and html unless it is empty, at the first element
// matching selector: a paste event and, unless prevented, the text added to the
// end of a text control's value with beforeinput and input.
func (d *Document) Paste(selector, text, html string) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	dt := changeset.NewDataTransfer()
	dt.SetData("text/plain", text)
	if html != "" {
		dt.SetData("text/html", html)
	}
	d.inBatch(func() {
		if !d.fire(n, changeset.Event{Type: "paste", DataTransfer: dt}) && editable(n) {
			d.edit(n, d.valueOf(n)+text, "insertFromPaste", text, nil)
		}
	})
	return nil
}

// Copy copies the first element matching selector and returns the text that
// reaches the clipboard: what a handler put there when it prevented the
// default, else a text control's value or the element's text.
func (d *Document) Copy(selector string) (text string, prevented bool, err error) {
	return d.copyOrCut(selector, "copy")
}

// Cut is [Document.Copy] with the cut event; unless prevented it also empties
// a text control.
func (d *Document) Cut(selector string) (text string, prevented bool, err error) {
	return d.copyOrCut(selector, "cut")
}

func (d *Document) copyOrCut(selector, typ string) (text string, prevented bool, err error) {
	n, err := d.Query(selector)
	if err != nil {
		return "", false, err
	}
	dt := changeset.NewDataTransfer()
	d.inBatch(func() {
		if prevented = d.fire(n, changeset.Event{Type: typ, DataTransfer: dt}); prevented {
			text = dt.Data("text/plain")
			return
		}
		if n.tag != "input" && n.tag != "textarea" {
			text = n.TextContent()
			return
		}
		text = d.valueOf(n)
		if typ == "cut" && editable(n) {
			d.edit(n, "", "deleteByCut", "", nil)
		}
	})
	return text, prevented, nil
}

// Compose types into the first element matching selector through an input
// method: steps are the successive compositions and committed the text that
// ends it, appended to a text control's value.
func (d *Document) Compose(selector string, steps []string, committed string) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	d.inBatch(func() {
		text := editable(n)
		base := ""
		if text {
			base = d.valueOf(n)
		}
		type_ := func(s string, composing bool) {
			if !text {
				return
			}
			n.props.set("value", base+s)
			d.fire(n, changeset.Event{Type: "input", InputType: "insertCompositionText", Data: s, IsComposing: composing, Value: base + s})
		}
		d.fire(n, changeset.Event{Type: "compositionstart"})
		for _, s := range steps {
			if text {
				d.fire(n, changeset.Event{Type: "beforeinput", InputType: "insertCompositionText", Data: s, IsComposing: true})
			}
			d.fire(n, changeset.Event{Type: "compositionupdate", Data: s})
			type_(s, true)
		}
		if text {
			n.props.set("value", base+committed)
		}
		d.fire(n, changeset.Event{Type: "compositionend", Data: committed})
		type_(committed, false)
	})
	return nil
}

// Drag drags the first element matching from and lets go over the first one
// matching to: dragstart and drag at the source; dragenter and dragover at the
// target; drop there if dragover was prevented, else dragleave; dragend at the
// source. All share one [changeset.DataTransfer]. A prevented dragstart ends it
// at once.
func (d *Document) Drag(from, to string) error {
	src, err := d.Query(from)
	if err != nil {
		return err
	}
	dst, err := d.Query(to)
	if err != nil {
		return err
	}
	dt := changeset.NewDataTransfer()
	ev := func(n *Node, typ string) bool {
		return d.fire(n, changeset.Event{Type: typ, DataTransfer: dt, Buttons: 1})
	}
	d.inBatch(func() {
		if ev(src, "dragstart") {
			return
		}
		ev(src, "drag")
		ev(dst, "dragenter")
		accepted := ev(dst, "dragover")
		if accepted && dt.DropEffect == changeset.DragNone {
			for _, e := range []changeset.DragEffects{changeset.DragCopy, changeset.DragMove, changeset.DragLink} {
				if dt.EffectAllowed&e != 0 {
					dt.DropEffect = e
					break
				}
			}
		}
		if accepted = accepted && dt.DropEffect&dt.EffectAllowed != 0; accepted {
			ev(dst, "drop")
		} else {
			dt.DropEffect = changeset.DragNone
			ev(dst, "dragleave")
		}
		ev(src, "dragend")
	})
	return nil
}

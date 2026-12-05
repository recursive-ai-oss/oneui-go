package dom

import (
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// Form submission follows the HTML Standard: the activation behaviour of
// submit buttons (4.10.18.5, 4.10.6), the form owner (4.10.18.3), implicit
// submission (4.10.21.2) and the submit algorithm (4.10.21.3). A document has
// no navigation, so a submission ends with the cancelable, bubbling submit
// event at the form: whatever a listener does about it is all there is.

// formOwner returns the form a listed element belongs to (4.10.18.3): the form
// its form attribute names when it names one in the document, else its nearest
// form ancestor. It is nil when there is none.
func (d *Document) formOwner(n *Node) *Node {
	if id, ok := n.attrs.get("form"); ok {
		// A form attribute that names no form element detaches the control,
		// even inside a form.
		for x := range d.root.Descendants() {
			if x.tag == "form" && x.ns == "" {
				if xid, _ := x.attrs.get("id"); xid == id {
					return x
				}
			}
		}
		return nil
	}
	for x := n.parent; x != nil; x = x.parent {
		if x.tag == "form" && x.ns == "" {
			return x
		}
	}
	return nil
}

// isSubmitButton reports whether n is a submit button (4.10.6, 4.10.5.1.18,
// 4.10.5.1.19): a button whose type is not button or reset (a missing or
// unknown type is submit; keywords are ASCII case-insensitive), or an input of
// type submit or image.
func isSubmitButton(n *Node) bool {
	if n.ns != "" {
		return false
	}
	t, _ := n.attrs.get("type")
	t = strings.ToLower(t)
	switch n.tag {
	case "button":
		return t != "button" && t != "reset"
	case "input":
		return t == "submit" || t == "image"
	}
	return false
}

// isImplicitSubmissionField reports whether an input is one of the types that
// block or trigger implicit submission (4.10.21.2): the text-like types, with
// a missing or unknown type being text.
func isImplicitSubmissionField(n *Node) bool {
	if n.tag != "input" || n.ns != "" {
		return false
	}
	t, _ := n.attrs.get("type")
	switch strings.ToLower(t) {
	case "checkbox", "radio", "range", "color", "file", "hidden", "submit", "image", "reset", "button":
		return false
	}
	return true
}

// submitFrom runs the activation behaviour of the submit button n: it submits
// n's form owner with n as the submitter, if n is connected, enabled and owned.
func (d *Document) submitFrom(n *Node) {
	if !isSubmitButton(n) || isDisabled(n) || d.nodes.get(n.id) != n {
		return
	}
	if f := d.formOwner(n); f != nil {
		d.submitForm(f, n)
	}
}

// submitForm is the submit algorithm (4.10.21.3). Unless the submitter has
// formnovalidate or the form has novalidate, the form is validated
// interactively first: an invalid control gets an invalid event, the first one
// takes focus, and nothing is submitted. Then submit is fired at the form.
func (d *Document) submitForm(f, submitter *Node) {
	if d.nodes.get(f.id) != f {
		return // a form outside the document is not submitted
	}
	_, noValidate := f.attrs.get("novalidate")
	if submitter != nil {
		if _, ok := submitter.attrs.get("formnovalidate"); ok {
			noValidate = true
		}
	}
	if !noValidate {
		var bad []*Node
		for _, c := range d.formControls(f) {
			if d.isInvalid(c) {
				bad = append(bad, c)
			}
		}
		if len(bad) > 0 {
			for _, c := range bad {
				d.fire(c, changeset.Event{Type: "invalid"})
			}
			if d.nodes.get(bad[0].id) == bad[0] && d.IsFocusable(bad[0]) {
				d.focusNode(bad[0])
				d.flushEvents()
			}
			return
		}
	}
	d.fire(f, changeset.Event{Type: "submit"})
}

// formControls lists the listed form-associated elements whose form owner is
// f, in tree order (4.10.18.3).
func (d *Document) formControls(f *Node) []*Node {
	var out []*Node
	for x := range d.root.Descendants() {
		switch x.tag {
		case "button", "input", "select", "textarea", "fieldset", "output", "object":
			if x.ns == "" && d.formOwner(x) == f {
				out = append(out, x)
			}
		}
	}
	return out
}

// isInvalid reports whether c suffers from a missing value (the required
// attribute, 4.10.18.4 and the per-type rules in 4.10.5.1) and so blocks
// interactive validation. Disabled, read-only and hidden controls, buttons and
// controls inside a datalist are barred from constraint validation.
func (d *Document) isInvalid(c *Node) bool {
	if _, ok := c.attrs.get("required"); !ok || isDisabled(c) {
		return false
	}
	for x := c.parent; x != nil; x = x.parent {
		if x.tag == "datalist" {
			return false
		}
	}
	_, readonly := c.attrs.get("readonly")
	switch c.tag {
	case "textarea":
		if readonly {
			return false
		}
		return d.valueOf(c) == ""
	case "select":
		return !d.hasSelectedValue(c)
	case "input":
		t, _ := c.attrs.get("type")
		switch strings.ToLower(t) {
		case "checkbox":
			return !isChecked(c)
		case "radio":
			for _, o := range d.radioGroup(c) {
				if isChecked(o) {
					return false
				}
			}
			return true
		case "hidden", "submit", "image", "reset", "button", "range", "color":
			return false
		}
		if readonly {
			return false
		}
		return d.valueOf(c) == ""
	}
	return false
}

// valueOf is a text control's current value: the value property a user or a
// binding set, else the value attribute (an input) or the text (a textarea).
func (d *Document) valueOf(c *Node) string {
	if v, ok := c.props.get("value"); ok {
		return v
	}
	if c.tag == "textarea" {
		return c.TextContent()
	}
	v, _ := c.attrs.get("value")
	return v
}

// hasSelectedValue reports whether a required select has a selected option
// whose value is not the empty placeholder (4.10.7: a select with a required
// attribute, no multiple and display size 1 is invalid while its placeholder
// label option is selected).
func (d *Document) hasSelectedValue(s *Node) bool {
	var first, picked *Node
	for o := range s.Descendants() {
		if o.tag != "option" {
			continue
		}
		if first == nil {
			first = o
		}
		if isSelectedOption(o) && picked == nil {
			picked = o
		}
	}
	if picked == nil {
		picked = first // no explicit selection: the first option is selected
	}
	if picked == nil {
		return false
	}
	v, ok := picked.attrs.get("value")
	if !ok {
		v = picked.TextContent()
	}
	return v != ""
}

func isSelectedOption(o *Node) bool {
	if v, ok := o.props.get("selected"); ok {
		return v == "true"
	}
	_, ok := o.attrs.get("selected")
	return ok
}

// implicitSubmit is the default action of Enter in a text-like field
// (4.10.21.2): the form's default button, its first submit button in tree
// order, gets a click, which submits; a disabled default button ends it. With
// no default button the form submits only if it has at most one field that
// blocks implicit submission.
func (d *Document) implicitSubmit(field *Node) {
	f := d.formOwner(field)
	if f == nil {
		return
	}
	var fields int
	for _, c := range d.formControls(f) {
		if isSubmitButton(c) {
			if !isDisabled(c) {
				d.activate(c)
			}
			return
		}
		if isImplicitSubmissionField(c) {
			fields++
		}
	}
	// No submit button: the loop above counted every blocking field.
	if fields <= 1 {
		d.submitForm(f, nil)
	}
}

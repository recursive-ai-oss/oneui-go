package dom

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// ---- focus ----------------------------------------------------------------

func tabindex(n *Node) (int, bool) {
	v, ok := n.attrs.get("tabindex")
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, false
	}
	return i, true
}

func hiddenOrNone(n *Node) bool {
	for x := n; x != nil && x.id != changeset.Root; x = x.parent {
		if _, ok := x.attrs.get("hidden"); ok {
			return true
		}
		if v, ok := x.style.get("display"); ok && strings.TrimSpace(v) == "none" {
			return true
		}
	}
	return false
}

// IsFocusable is the HTML focusable-area test the document uses: controls
// (button, select, textarea, input other than type=hidden), links and areas
// with href, contenteditable elements and any element with an integer
// tabindex, unless disabled, hidden, inert or display: none (inline).
func (d *Document) IsFocusable(n *Node) bool {
	if n == nil || n.tag == "" || n.id == changeset.Root || !d.attached(n) {
		return false
	}
	if n.isDialog() {
		_, open := n.attrs.get("open")
		if open && !d.inertNode(n) && !hiddenOrNone(n) {
			if _, ok := tabindex(n); ok {
				return true
			}
		}
	}
	if n.ns != "" {
		_, ok := tabindex(n)
		return ok && !d.inertNode(n) && !hiddenOrNone(n)
	}
	if hiddenOrNone(n) || d.inertNode(n) || isDisabled(n) {
		return false
	}
	if _, ok := tabindex(n); ok {
		return true
	}
	switch n.tag {
	case "button", "select", "textarea":
		return true
	case "input":
		t, _ := n.attrs.get("type")
		return strings.ToLower(t) != "hidden"
	case "a", "area":
		_, ok := n.attrs.get("href")
		return ok
	}
	if v, ok := n.attrs.get("contenteditable"); ok {
		v = strings.ToLower(v)
		return v == "" || v == "true" || v == "plaintext-only"
	}
	return false
}

// TabbableNodes returns the elements inside root that Tab reaches, in
// sequential focus order: positive tabindex ascending, then the rest in tree
// order. Negative tabindex, disabled, hidden, display: none and inert
// elements are left out. Radio groups are not collapsed to one stop.
func (d *Document) tabbable(root *Node) []*Node {
	type item struct {
		n   *Node
		idx int
		pos int
	}
	var items []item
	pos := 0
	for x := range root.Descendants() {
		if x.tag == "" || !d.IsFocusable(x) {
			continue
		}
		ti, has := tabindex(x)
		if has && ti < 0 {
			continue
		}
		items = append(items, item{x, ti, pos})
		pos++
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if (a.idx > 0) != (b.idx > 0) {
			return a.idx > 0
		}
		if a.idx > 0 && a.idx != b.idx {
			return a.idx < b.idx
		}
		return a.pos < b.pos
	})
	out := make([]*Node, len(items))
	for i, it := range items {
		out[i] = it.n
	}
	return out
}

// TabbableNodes implements [changeset.Queries].
func (d *Document) TabbableNodes(root changeset.NodeID) []changeset.NodeID {
	r := d.nodes.get(root)
	if r == nil {
		return nil
	}
	var out []changeset.NodeID
	for _, n := range d.tabbable(r) {
		out = append(out, n.id)
	}
	return out
}

// ActiveElement implements [changeset.Queries]: document.activeElement, or 0.
func (d *Document) ActiveElement() changeset.NodeID {
	if d.active == nil {
		return 0
	}
	return d.active.id
}

// Active returns document.activeElement, or nil when nothing is focused.
func (d *Document) Active() *Node { return d.active }

// IsFocused reports whether the first element matching selector is the active
// element. A selector matching nothing answers false.
func (d *Document) IsFocused(selector string) (bool, error) {
	n, err := d.Query(selector)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return n == d.active, nil
}

func (d *Document) focusNode(n *Node) {
	if n == d.active || !d.IsFocusable(n) {
		return
	}
	old := d.active
	d.active = n
	if old != nil {
		d.emit(old, changeset.Event{Type: "blur", RelatedTarget: n.id})
		d.emit(old, changeset.Event{Type: "focusout", RelatedTarget: n.id})
	}
	var rel changeset.NodeID
	if old != nil {
		rel = old.id
	}
	d.emit(n, changeset.Event{Type: "focus", RelatedTarget: rel})
	d.emit(n, changeset.Event{Type: "focusin", RelatedTarget: rel})
}

func (d *Document) blurNode(n *Node) {
	if n != d.active {
		return
	}
	d.active = nil
	d.emit(n, changeset.Event{Type: "blur"})
	d.emit(n, changeset.Event{Type: "focusout"})
}

// Focus moves focus to the first element matching selector if it is a
// focusable area (a no-op otherwise), raising blur, focusout, focus and
// focusin to listeners. It returns an error wrapping [ErrNotFound] when
// nothing matches.
func (d *Document) Focus(selector string) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	d.focusNode(n)
	d.flushEvents()
	return nil
}

// Blur removes focus from the first element matching selector if it has it.
func (d *Document) Blur(selector string) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	d.blurNode(n)
	d.flushEvents()
	return nil
}

// ---- events ---------------------------------------------------------------

func (d *Document) emit(n *Node, ev changeset.Event) {
	ev.Target = n.id
	d.events = append(d.events, queued{node: n, ev: ev})
}

// batcher is what a dispatcher with batches offers; a component context does (Context.Batch).
type batcher interface{ Batch(fn func()) }

// inBatch runs fn in a batch of a dispatcher that has them. The handlers an event, or one user
// action's run of events, reach change state together, and the consequences go out as a single
// change set, as when a browser runs them in one task.
func (d *Document) inBatch(fn func()) {
	if b, ok := d.dispatcher.(batcher); ok {
		b.Batch(fn)
		return
	}
	fn()
}

// flushEvents delivers queued events in order. It is not re-entered: a handler
// that makes the context apply a set (and so raise more events) only appends.
func (d *Document) flushEvents() {
	if d.flushing {
		return
	}
	d.flushing = true
	defer func() { d.flushing = false }()
	d.inBatch(func() {
		for len(d.events) > 0 {
			q := d.events[0]
			d.events = d.events[1:]
			if q.path != nil {
				d.deliverRemoved(q.path, q.ev)
			} else {
				d.deliver(q.node, q.ev)
			}
		}
	})
}

// deliver runs an event along its path and reports whether a listener
// prevented its default action.
func (d *Document) deliver(n *Node, ev changeset.Event) (prevented bool) {
	if d.dispatcher == nil {
		return false
	}
	ev.Target = n.id
	// HTML, the file upload state: the cancel of a file input bubbles, unlike
	// a dialog's.
	bubbles := ev.Bubbles() || ev.Type == "cancel" && isFileInput(n)
	for x := n; x != nil && x.id != changeset.Root; x = x.parent {
		if d.nodes.get(x.id) != x {
			break // removed by an earlier handler
		}
		if x.Listens(ev.Type) {
			ev.CurrentTarget = x.id
			d.dispatcher.Dispatch(x.id, &ev)
			if ev.PropagationStopped() {
				break
			}
		}
		if !bubbles {
			break
		}
	}
	// DOM Standard, "get the parent": the document and then the window end the path.
	if bubbles && !ev.PropagationStopped() {
		d.global(changeset.DocumentNode, &ev)
		if !ev.PropagationStopped() {
			d.global(changeset.WindowNode, &ev)
		}
	}
	return ev.DefaultPrevented()
}

// fire raises an event and delivers it at once, including events queued
// before it, so order is kept.
func (d *Document) fire(n *Node, ev changeset.Event) (prevented bool) {
	d.inBatch(func() {
		d.flushEvents()
		prevented = d.deliver(n, ev)
	})
	return prevented
}

// Dispatch delivers ev to the first element matching selector and up its
// ancestors, to each listener of that type, as a sink would. It returns
// whether a listener called PreventDefault. It runs no default action.
func (d *Document) Dispatch(selector string, ev changeset.Event) (prevented bool, err error) {
	n, err := d.Query(selector)
	if err != nil {
		return false, err
	}
	return d.fire(n, ev), nil
}

// Dispatch is [Document.Dispatch] for a node already in hand.
func (n *Node) Dispatch(ev changeset.Event) (prevented bool) { return n.doc.fire(n, ev) }

// focusRemoved queues blur and focusout for the focused element a, which is
// about to be removed with its ancestors up to the removed node.
func (d *Document) focusRemoved(a *Node) {
	var path []*Node
	for x := a; x != nil && x.id != changeset.Root; x = x.parent {
		path = append(path, x)
	}
	for _, t := range []string{"blur", "focusout"} {
		d.events = append(d.events, queued{node: a, ev: changeset.Event{Type: t, Target: a.id}, path: path})
	}
}

// deliverRemoved is deliver along a path taken before the nodes left the tree.
func (d *Document) deliverRemoved(path []*Node, ev changeset.Event) {
	if d.dispatcher == nil {
		return
	}
	for _, x := range path {
		if x.Listens(ev.Type) {
			ev.CurrentTarget = x.id
			d.dispatcher.Dispatch(x.id, &ev)
		}
		if !ev.Bubbles() || ev.PropagationStopped() {
			return
		}
	}
	d.global(changeset.DocumentNode, &ev)
	if !ev.PropagationStopped() {
		d.global(changeset.WindowNode, &ev)
	}
}

// Click does what a click on the first element matching selector does in a
// browser, minus pointer geometry: the nearest focusable ancestor-or-self
// takes focus; a click event goes out; unless a listener prevented it, a
// checkbox toggles, a radio button is selected (and its group's others
// cleared), each followed by input and change events, and a label focuses and
// clicks its control. A click that was not prevented on a submit button (a
// button of type submit or no type, an input of type submit or image) submits
// the button's form owner: the form is validated, and a submit event follows
// at the form. A disabled control ignores the click entirely.
func (d *Document) Click(selector string) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	n.Click()
	return nil
}

// Click is [Document.Click] for a node already in hand.
func (n *Node) Click() {
	d := n.doc
	for x := n; x != nil; x = x.parent {
		if isFormControl(x) && isDisabled(x) {
			return
		}
	}
	for x := n; x != nil && x.id != changeset.Root; x = x.parent {
		if d.IsFocusable(x) {
			d.focusNode(x)
			d.flushEvents()
			break
		}
	}
	d.activate(n)
}

// activate sends a click and runs its default action. The click, a submit it
// causes and what the handlers change are one user action, so they go out as
// one change set.
func (d *Document) activate(n *Node) {
	d.inBatch(func() { d.activateNow(n) })
}

func (d *Document) activateNow(n *Node) {
	if d.fire(n, changeset.Event{Type: "click"}) {
		return
	}
	// The click's default action belongs to the control that was clicked, or
	// for a label, the control it labels.
	if n.tag == "input" {
		d.toggle(n)
		d.submitFrom(n)
		return
	}
	for x := n; x != nil && x.id != changeset.Root; x = x.parent {
		switch x.tag {
		case "button":
			// A click anywhere inside a button activates the button
			// (HTML 4.10.6: a submit button submits its form owner).
			d.submitFrom(x)
			return
		case "a", "select", "textarea":
			return // interactive content: no label activation through it
		case "label":
			if c := d.labelControl(x); c != nil && c != n && !isDisabled(c) {
				d.focusNode(c)
				d.flushEvents()
				d.activate(c)
			}
			return
		}
	}
}

func (d *Document) toggle(n *Node) {
	t, _ := n.attrs.get("type")
	switch strings.ToLower(t) {
	case "checkbox":
		cur := false
		if v, ok := n.props.get("checked"); ok {
			cur = v == "true"
		} else if _, ok := n.attrs.get("checked"); ok {
			cur = true
		}
		n.props.set("checked", strconv.FormatBool(!cur))
	case "radio":
		if v, ok := n.props.get("checked"); ok && v == "true" {
			return
		}
		for _, o := range d.radioGroup(n) {
			if o != n && isChecked(o) {
				o.props.set("checked", "false")
			}
		}
		n.props.set("checked", "true")
	default:
		return
	}
	d.fire(n, changeset.Event{Type: "input", Checked: isChecked(n)})
	d.fire(n, changeset.Event{Type: "change", Checked: isChecked(n)})
}

// radioGroup lists the radio buttons sharing n's name within the same form (or
// the whole document when n has no form).
func (d *Document) radioGroup(n *Node) []*Node {
	name, _ := n.attrs.get("name")
	if name == "" {
		return []*Node{n}
	}
	var form *Node
	for x := n.parent; x != nil; x = x.parent {
		if x.tag == "form" {
			form = x
			break
		}
	}
	scope := d.root
	if form != nil {
		scope = form
	}
	var out []*Node
	for x := range scope.Descendants() {
		if x.tag != "input" {
			continue
		}
		if t, _ := x.attrs.get("type"); strings.ToLower(t) != "radio" {
			continue
		}
		if nm, _ := x.attrs.get("name"); nm == name {
			out = append(out, x)
		}
	}
	return out
}

func isLabelable(n *Node) bool {
	switch n.tag {
	case "button", "meter", "output", "progress", "select", "textarea":
		return true
	case "input":
		t, _ := n.attrs.get("type")
		return strings.ToLower(t) != "hidden"
	}
	return false
}

// labelControl returns the control a label labels: the element its for names,
// or its first labelable descendant.
func (d *Document) labelControl(l *Node) *Node {
	if f, ok := l.attrs.get("for"); ok {
		for x := range d.root.Descendants() {
			if id, ok := x.attrs.get("id"); ok && id == f && x.tag != "" {
				if isLabelable(x) {
					return x
				}
				return nil
			}
		}
		return nil
	}
	for x := range l.Descendants() {
		if x.tag != "" && isLabelable(x) {
			return x
		}
	}
	return nil
}

// Input types a value into the first element matching selector, as a user
// does: it sets the control's value property, then raises an input event
// carrying the value and, when change is true, a change event. It returns an
// error wrapping [ErrNotFound] when nothing matches.
func (d *Document) Input(selector, value string, change bool) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	n.Input(value, change)
	return nil
}

// Input is [Document.Input] for a node already in hand.
func (n *Node) Input(value string, change bool) {
	d := n.doc
	typed, data := "insertReplacementText", value
	switch old := d.valueOf(n); {
	case strings.HasPrefix(value, old):
		typed, data = "insertText", value[len(old):]
	case strings.HasPrefix(old, value):
		typed, data = "deleteContentBackward", ""
	}
	if !d.edit(n, value, typed, data, nil) {
		return
	}
	if change {
		d.fire(n, changeset.Event{Type: "change", Value: value})
	}
}

// Press presses and releases a key. key is a KeyboardEvent.key value ("Enter",
// "Tab", " ", "a"). It goes to the focused element, or to nothing when none
// has focus. Unless a keydown listener prevents it: Tab moves focus along the
// tab order (Shift+Tab backwards, wrapping, tabindex="-1" skipped); Enter
// clicks a button, a button-type input or a link with href, and in a text-like
// field submits the form implicitly (HTML 4.10.21.2); Space clicks a
// button, a button-type input, a checkbox or a radio button when the key is
// released (and keyup is not prevented).
func (d *Document) Press(key string, mods changeset.Modifiers) {
	d.pressOn(d.active, key, mods)
}

// PressOn is [Document.Press] aimed at the first element matching selector,
// focused or not.
func (d *Document) PressOn(selector, key string, mods changeset.Modifiers) error {
	n, err := d.Query(selector)
	if err != nil {
		return err
	}
	d.pressOn(n, key, mods)
	return nil
}

func isButtonInput(n *Node) bool {
	if n.tag != "input" {
		return false
	}
	t, _ := n.attrs.get("type")
	switch strings.ToLower(t) {
	case "button", "submit", "reset", "image":
		return true
	}
	return false
}

func (d *Document) pressOn(n *Node, key string, mods changeset.Modifiers) {
	d.inBatch(func() { d.pressNow(n, key, mods) })
}

func (d *Document) pressNow(n *Node, key string, mods changeset.Modifiers) {
	down := changeset.Event{Type: "keydown", Key: key, Modifiers: mods}
	prevented := false
	if n != nil {
		prevented = d.fire(n, down)
	}
	if !prevented {
		switch {
		case key == "Tab":
			d.tab(n, mods&changeset.ModShift != 0)
		case key == "Enter" && n != nil:
			if n.tag == "button" || isButtonInput(n) {
				d.activate(n)
			} else if isImplicitSubmissionField(n) {
				// HTML 4.10.21.2: Enter in a text-like field submits implicitly.
				d.implicitSubmit(n)
			} else if _, ok := n.attrs.get("href"); ok && n.tag == "a" {
				d.activate(n)
			}
		}
	}
	if n == nil {
		return
	}
	upPrevented := d.fire(n, changeset.Event{Type: "keyup", Key: key, Modifiers: mods})
	if key == " " && !prevented && !upPrevented && d.nodes.get(n.id) == n {
		t, _ := n.attrs.get("type")
		t = strings.ToLower(t)
		if n.tag == "button" || isButtonInput(n) || (n.tag == "input" && (t == "checkbox" || t == "radio")) {
			d.activate(n)
		}
	}
}

func (d *Document) tab(from *Node, back bool) {
	order := d.tabbable(d.root)
	if len(order) == 0 {
		return
	}
	at := -1
	for i, x := range order {
		if x == from {
			at = i
		}
	}
	var next *Node
	switch {
	case at < 0 && back:
		next = order[len(order)-1]
	case at < 0:
		next = order[0]
	case back:
		next = order[(at-1+len(order))%len(order)]
	default:
		next = order[(at+1)%len(order)]
	}
	d.focusNode(next)
	d.flushEvents()
}

func isFileInput(n *Node) bool {
	t, _ := n.attrs.get("type")
	return n.tag == "input" && strings.EqualFold(t, "file")
}

package dom

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneui/changeset"
)

// Tri is a tri-state accessibility value: an attribute that may be absent,
// false, true or mixed.
type Tri uint8

// The tri-state values.
const (
	Unset Tri = iota
	False
	True
	Mixed
)

// String returns "", "false", "true" or "mixed".
func (t Tri) String() string { return [...]string{"", "false", "true", "mixed"}[t] }

// States are the accessibility states and properties of an element, per
// WAI-ARIA 1.2 with the native HTML equivalents of HTML-AAM mapped in.
type States struct {
	Disabled      bool // aria-disabled, or natively disabled
	Hidden        bool // excluded from the accessibility tree
	Focused       bool // the document's active element
	Required      bool
	ReadOnly      bool
	Busy          bool
	Modal         bool
	Checked       Tri // checkbox, radio, switch and menu item checkboxes
	Pressed       Tri // toggle buttons
	Selected      Tri // options, tabs, rows
	Expanded      Tri // disclosure widgets, details
	Invalid       Tri // aria-invalid, true for "grammar" and "spelling" too
	Current       string
	Level         int    // heading level, aria-level; 0 when none
	HasPopup      string // aria-haspopup, "" when absent or false
	Orientation   string
	Value         string // aria-valuetext, or the control's value
	Min, Max, Now float64
	HasRange      bool // Min, Max and Now are set (aria-valuemin/max/now, progress, meter, range)
}

// Accessible is the accessibility view of one element.
type Accessible struct {
	Role        string
	Name        string
	Description string
	States      States
}

// AXNode is a node of the accessibility tree.
type AXNode struct {
	Node *Node
	Accessible
	Children []*AXNode
}

var ariaRoles = map[string]bool{}

func init() {
	for _, r := range strings.Fields(`alert alertdialog application article banner blockquote button caption cell checkbox code columnheader combobox
	complementary contentinfo definition deletion dialog directory document emphasis feed figure form generic grid gridcell group heading img insertion link list
	listbox listitem log main marquee math meter menu menubar menuitem menuitemcheckbox menuitemradio navigation none note option paragraph presentation
	progressbar radio radiogroup region row rowgroup rowheader scrollbar search searchbox separator slider spinbutton status strong subscript superscript
	switch tab table tablist tabpanel term textbox time timer toolbar tooltip tree treegrid treeitem`) {
		ariaRoles[r] = true
	}
}

// nameFromContent lists the roles that take their name from content
// (WAI-ARIA 1.2, "Name From: contents").
var nameFromContent = map[string]bool{}

func init() {
	for _, r := range strings.Fields(`button cell checkbox columnheader gridcell heading link menuitem menuitemcheckbox menuitemradio option radio row rowheader
	switch tab tooltip treeitem`) {
		nameFromContent[r] = true
	}
}

func (n *Node) attr(name string) string {
	v, _ := n.attrs.get(name)
	return v
}

func (n *Node) hasAttr(name string) bool {
	_, ok := n.attrs.get(name)
	return ok
}

func inputType(n *Node) string {
	t := strings.ToLower(strings.TrimSpace(n.attr("type")))
	switch t {
	case "hidden", "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time", "datetime-local",
		"number", "range", "color", "checkbox", "radio", "file", "submit", "image", "reset", "button":
		return t
	}
	return "text"
}

// Role returns the element's WAI-ARIA role: the first recognised token of its
// role attribute, else the implicit role HTML-AAM gives its tag. "generic" is
// returned for elements with no semantics (div, span); "" for text nodes, the
// root container and elements with no role of their own (for example a label).
// An explicit role of none or presentation is ignored on an element that is
// focusable or has a global ARIA attribute, as WAI-ARIA 1.2 "Presentational
// Roles Conflict Resolution" requires.
func (d *Document) Role(n *Node) string {
	if n == nil || n.tag == "" || n.id == changeset.Root {
		return ""
	}
	for _, tok := range strings.Fields(n.attr("role")) {
		tok = strings.ToLower(tok)
		if !ariaRoles[tok] {
			continue
		}
		if (tok == "none" || tok == "presentation") && (d.IsFocusable(n) || hasGlobalAria(n)) {
			break
		}
		return tok
	}
	return d.implicitRole(n)
}

func hasGlobalAria(n *Node) bool {
	for _, a := range n.attrs {
		switch a.k {
		case "aria-atomic", "aria-busy", "aria-controls", "aria-current", "aria-describedby", "aria-details", "aria-disabled",
			"aria-dropeffect", "aria-errormessage", "aria-flowto", "aria-grabbed", "aria-haspopup", "aria-hidden", "aria-invalid",
			"aria-keyshortcuts", "aria-label", "aria-labelledby", "aria-live", "aria-owns", "aria-relevant", "aria-roledescription":
			return true
		}
	}
	return false
}

func (d *Document) implicitRole(n *Node) string {
	if n.ns != "" {
		switch n.tag {
		case "svg":
			return "graphics-document"
		}
		return "generic"
	}
	switch n.tag {
	case "a", "area":
		if n.hasAttr("href") {
			return "link"
		}
		return "generic"
	case "article":
		return "article"
	case "aside":
		return "complementary"
	case "blockquote":
		return "blockquote"
	case "button":
		return "button"
	case "caption":
		return "caption"
	case "code":
		return "code"
	case "datalist":
		return "listbox"
	case "dd":
		return "definition"
	case "del":
		return "deletion"
	case "details", "fieldset", "optgroup":
		return "group"
	case "dfn", "dt":
		return "term"
	case "dialog":
		return "dialog"
	case "em":
		return "emphasis"
	case "figure":
		return "figure"
	case "footer":
		if d.inSectioning(n) {
			return "generic"
		}
		return "contentinfo"
	case "form":
		if d.hasName(n) {
			return "form"
		}
		return "generic"
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return "heading"
	case "header":
		if d.inSectioning(n) {
			return "generic"
		}
		return "banner"
	case "hr":
		return "separator"
	case "img":
		if v, ok := n.attrs.get("alt"); ok && v == "" && !hasGlobalAria(n) {
			return "presentation"
		}
		return "img"
	case "input":
		return d.inputRole(n)
	case "ins":
		return "insertion"
	case "li":
		if p := n.parent; p != nil && (p.tag == "ul" || p.tag == "ol" || p.tag == "menu") {
			return "listitem"
		}
		return "generic"
	case "main":
		return "main"
	case "math":
		return "math"
	case "menu", "ol", "ul":
		return "list"
	case "meter":
		return "meter"
	case "nav":
		return "navigation"
	case "option":
		return "option"
	case "output":
		return "status"
	case "p":
		return "paragraph"
	case "progress":
		return "progressbar"
	case "search":
		return "search"
	case "section":
		if d.hasName(n) {
			return "region"
		}
		return "generic"
	case "select":
		if n.hasAttr("multiple") || sizeOf(n) > 1 {
			return "listbox"
		}
		return "combobox"
	case "strong":
		return "strong"
	case "sub":
		return "subscript"
	case "sup":
		return "superscript"
	case "table":
		return "table"
	case "tbody", "tfoot", "thead":
		return "rowgroup"
	case "td":
		if t := enclosing(n, "table"); t != nil && (t.attr("role") == "grid" || t.attr("role") == "treegrid") {
			return "gridcell"
		}
		return "cell"
	case "textarea":
		return "textbox"
	case "th":
		if n.attr("scope") == "row" || n.attr("scope") == "rowgroup" {
			return "rowheader"
		}
		return "columnheader"
	case "time":
		return "time"
	case "tr":
		return "row"
	case "summary", "label", "legend", "figcaption", "html", "body", "head", "title", "script", "style", "template", "slot":
		return ""
	}
	return "generic"
}

func sizeOf(n *Node) int {
	v, err := strconv.Atoi(strings.TrimSpace(n.attr("size")))
	if err != nil {
		return 0
	}
	return v
}

func enclosing(n *Node, tag string) *Node {
	for x := n.parent; x != nil; x = x.parent {
		if x.tag == tag {
			return x
		}
	}
	return nil
}

func (d *Document) inSectioning(n *Node) bool {
	for x := n.parent; x != nil; x = x.parent {
		switch x.tag {
		case "article", "aside", "main", "nav", "section", "blockquote", "body", "details", "dialog", "fieldset", "figure", "td":
			return true
		}
	}
	return false
}

func (d *Document) hasName(n *Node) bool {
	return n.hasAttr("aria-label") && strings.TrimSpace(n.attr("aria-label")) != "" || n.hasAttr("aria-labelledby") || n.hasAttr("title")
}

func (d *Document) inputRole(n *Node) string {
	switch t := inputType(n); t {
	case "button", "image", "reset", "submit":
		return "button"
	case "checkbox":
		return "checkbox"
	case "radio":
		return "radio"
	case "range":
		return "slider"
	case "number":
		return "spinbutton"
	case "search":
		if n.hasAttr("list") {
			return "combobox"
		}
		return "searchbox"
	case "email", "tel", "text", "url":
		if n.hasAttr("list") {
			return "combobox"
		}
		return "textbox"
	case "hidden":
		return ""
	case "password":
		return "textbox"
	}
	return "generic"
}

// ---- hidden, states --------------------------------------------------------

// IsHidden reports whether the element is excluded from the accessibility
// tree: hidden attribute, display: none or visibility: hidden inline, or
// aria-hidden="true" on it or an ancestor.
func (d *Document) IsHidden(n *Node) bool {
	for x := n; x != nil && x.id != changeset.Root; x = x.parent {
		if x.tag == "" {
			continue
		}
		if x.hasAttr("hidden") || x.attr("aria-hidden") == "true" {
			return true
		}
		if v, ok := x.style.get("display"); ok && strings.TrimSpace(v) == "none" {
			return true
		}
		if v, ok := x.style.get("visibility"); ok && (strings.TrimSpace(v) == "hidden" || strings.TrimSpace(v) == "collapse") {
			return true
		}
	}
	return false
}

func ariaTri(n *Node, name string) Tri {
	switch strings.ToLower(strings.TrimSpace(n.attr(name))) {
	case "true":
		return True
	case "false":
		return False
	case "mixed":
		return Mixed
	}
	return Unset
}

func boolAttr(n *Node, name string) bool { return ariaTri(n, name) == True }

// States returns the element's accessibility states.
func (d *Document) States(n *Node) States {
	var s States
	if n == nil || n.tag == "" {
		return s
	}
	role := d.Role(n)
	s.Hidden = d.IsHidden(n)
	s.Focused = d.active == n
	s.Disabled = boolAttr(n, "aria-disabled") || (isFormControl(n) && isDisabled(n))
	s.Required = boolAttr(n, "aria-required") || (n.hasAttr("required") && (n.tag == "input" || n.tag == "select" || n.tag == "textarea"))
	s.ReadOnly = boolAttr(n, "aria-readonly") || (n.hasAttr("readonly") && (n.tag == "input" || n.tag == "textarea"))
	s.Busy = boolAttr(n, "aria-busy")
	s.Modal = boolAttr(n, "aria-modal")
	if v := ariaTri(n, "aria-invalid"); v != Unset {
		s.Invalid = v
	} else if sv := n.attr("aria-invalid"); sv == "grammar" || sv == "spelling" {
		s.Invalid = True
	}
	s.Current = n.attr("aria-current")
	if s.Current == "false" {
		s.Current = ""
	}
	if hp := n.attr("aria-haspopup"); hp != "" && hp != "false" {
		s.HasPopup = hp
	}
	s.Orientation = n.attr("aria-orientation")

	switch role {
	case "checkbox", "radio", "switch", "menuitemcheckbox", "menuitemradio":
		if v := ariaTri(n, "aria-checked"); v != Unset && !(n.tag == "input" && (inputType(n) == "checkbox" || inputType(n) == "radio")) {
			s.Checked = v
		} else if n.tag == "input" {
			switch {
			case n.props.has("indeterminate", "true"):
				s.Checked = Mixed
			case isChecked(n):
				s.Checked = True
			default:
				s.Checked = False
			}
		} else if v != Unset {
			s.Checked = v
		}
	}
	if role == "button" {
		s.Pressed = ariaTri(n, "aria-pressed")
	}
	switch role {
	case "option", "tab", "row", "gridcell", "cell", "columnheader", "rowheader", "treeitem":
		s.Selected = ariaTri(n, "aria-selected")
		if n.tag == "option" && s.Selected == Unset {
			s.Selected = False
			if isChecked(n) {
				s.Selected = True
			}
		}
	}
	if v := ariaTri(n, "aria-expanded"); v != Unset {
		s.Expanded = v
	} else if n.tag == "details" {
		s.Expanded = False
		if n.hasAttr("open") {
			s.Expanded = True
		}
	}
	if role == "heading" {
		if lv, err := strconv.Atoi(strings.TrimSpace(n.attr("aria-level"))); err == nil && lv > 0 {
			s.Level = lv
		} else if len(n.tag) == 2 && n.tag[0] == 'h' && n.tag[1] >= '1' && n.tag[1] <= '6' {
			s.Level = int(n.tag[1] - '0')
		} else {
			s.Level = 2 // WAI-ARIA 1.2: heading's default aria-level
		}
	} else if lv, err := strconv.Atoi(strings.TrimSpace(n.attr("aria-level"))); err == nil && lv > 0 {
		s.Level = lv
	}
	switch role {
	case "slider", "spinbutton", "progressbar", "meter", "scrollbar":
		s.setRange(n, role)
	case "textbox", "searchbox", "combobox":
		s.Value, _ = n.props.get("value")
		if s.Value == "" {
			s.Value = n.attr("value")
		}
	}
	if t := n.attr("aria-valuetext"); t != "" {
		s.Value = t
	}
	return s
}

func (p kvs) has(k, v string) bool {
	x, ok := p.get(k)
	return ok && x == v
}

func (s *States) setRange(n *Node, role string) {
	num := func(name string) (float64, bool) {
		f, err := strconv.ParseFloat(strings.TrimSpace(n.attr(name)), 64)
		return f, err == nil
	}
	min, max, def := 0.0, 100.0, 0.0
	if role == "slider" || role == "scrollbar" {
		def = 50
	}
	if n.tag == "progress" {
		max = 1
		if m, ok := num("max"); ok && m > 0 {
			max = m
		}
	} else if n.tag == "meter" || (n.tag == "input" && inputType(n) == "range") {
		if m, ok := num("min"); ok {
			min = m
		}
		if m, ok := num("max"); ok {
			max = m
		}
	}
	if m, ok := num("aria-valuemin"); ok {
		min = m
	}
	if m, ok := num("aria-valuemax"); ok {
		max = m
	}
	now, ok := num("aria-valuenow")
	if !ok {
		if v, has := n.props.get("value"); has {
			now, ok = parseFloatOK(v)
		}
		if !ok {
			now, ok = num("value")
		}
	}
	if !ok && role != "progressbar" {
		now = def
		ok = true
	}
	if !ok && role == "progressbar" && n.tag != "progress" {
		return // an indeterminate progress bar has no value
	}
	if !ok {
		return
	}
	s.Min, s.Max, s.Now, s.HasRange = min, max, now, true
}

func parseFloatOK(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil
}

// ---- name and description --------------------------------------------------

// AccessibleName computes the element's accessible name by the Accessible Name
// and Description Computation 1.2: aria-labelledby, aria-label, the native
// label (label elements, alt, value of button inputs, caption, legend,
// figcaption, SVG title), content for roles that take their name from it, then
// the title attribute. Whitespace is collapsed. An unnamed element answers "".
func (d *Document) AccessibleName(n *Node) string {
	if n == nil || n.tag == "" {
		return ""
	}
	c := &nameCalc{d: d, visited: map[*Node]bool{}}
	return collapse(c.name(n, false, false, false))
}

// AccessibleDescription computes the element's accessible description:
// aria-describedby, else the title attribute when the name did not use it.
func (d *Document) AccessibleDescription(n *Node) string {
	if n == nil || n.tag == "" {
		return ""
	}
	if ids := strings.Fields(n.attr("aria-describedby")); len(ids) > 0 {
		var parts []string
		for _, id := range ids {
			if r := d.byID(id); r != nil {
				c := &nameCalc{d: d, visited: map[*Node]bool{}}
				parts = append(parts, collapse(c.name(r, true, false, false)))
			}
		}
		if s := strings.TrimSpace(strings.Join(parts, " ")); s != "" {
			return s
		}
	}
	if t := collapse(n.attr("title")); t != "" && t != d.AccessibleName(n) {
		return t
	}
	return ""
}

func (d *Document) byID(id string) *Node {
	for x := range d.root.Descendants() {
		if x.tag != "" && x.attr("id") == id {
			return x
		}
	}
	return nil
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

type nameCalc struct {
	d       *Document
	visited map[*Node]bool
}

var inlineTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "bdi": true, "bdo": true, "cite": true, "code": true, "data": true, "dfn": true, "em": true, "i": true,
	"kbd": true, "mark": true, "q": true, "s": true, "samp": true, "small": true, "span": true, "strong": true, "sub": true, "sup": true,
	"time": true, "u": true, "var": true, "wbr": true, "label": true, "font": true,
}

// name is steps 2A to 2I of accname 1.2. ref: traversing from a labelledby or
// describedby reference; inLabel: inside the computation of another element's
// name (children contribute by content whatever their role); skipSelf: do not
// apply 2B again.
func (c *nameCalc) name(n *Node, ref, inLabel, skipRefs bool) string {
	d := c.d
	if n.tag == "" {
		return n.data
	}
	if c.visited[n] {
		return ""
	}
	c.visited[n] = true
	defer delete(c.visited, n)

	// 2A hidden: not part of the tree and not directly referenced.
	if d.IsHidden(n) && !ref {
		return ""
	}
	// 2B aria-labelledby
	if !skipRefs {
		if ids := strings.Fields(n.attr("aria-labelledby")); len(ids) > 0 {
			var parts []string
			for _, id := range ids {
				if r := d.byID(id); r != nil {
					parts = append(parts, collapse(c.name(r, true, false, true)))
				}
			}
			if s := strings.TrimSpace(strings.Join(parts, " ")); s != "" {
				return s
			}
		}
	}
	// 2C aria-label
	if s := collapse(n.attr("aria-label")); s != "" {
		return s
	}
	role := d.Role(n)
	// 2E embedded control inside a label
	if inLabel {
		switch role {
		case "textbox", "searchbox", "combobox", "spinbutton":
			if n.tag == "select" {
				return c.selectedText(n)
			}
			v, _ := n.props.get("value")
			if v == "" {
				v = n.attr("value")
			}
			return v
		case "listbox":
			return c.selectedText(n)
		case "slider", "meter", "progressbar":
			st := d.States(n)
			if st.Value != "" {
				return st.Value
			}
			if st.HasRange {
				return strconv.FormatFloat(st.Now, 'f', -1, 64)
			}
		}
	}
	// 2D native text alternative
	if s, ok := c.native(n, role); ok {
		return s
	}
	// 2F name from content
	if nameFromContent[role] || inLabel || ref {
		if s := c.content(n, ref); strings.TrimSpace(s) != "" {
			return s
		}
	}
	// 2I tooltip
	if s := collapse(n.attr("title")); s != "" {
		return s
	}
	return ""
}

func (c *nameCalc) selectedText(n *Node) string {
	var parts []string
	for x := range n.Descendants() {
		if x.tag == "option" && isChecked(x) {
			parts = append(parts, collapse(x.TextContent()))
		}
	}
	if len(parts) == 0 && n.tag == "select" && !n.hasAttr("multiple") {
		for x := range n.Descendants() {
			if x.tag == "option" {
				return collapse(x.TextContent())
			}
		}
	}
	return strings.Join(parts, " ")
}

func (c *nameCalc) content(n *Node, ref bool) string {
	var sb strings.Builder
	for _, ch := range n.children {
		s := c.name(ch, ref, true, true)
		if ch.tag != "" && !inlineTags[ch.tag] {
			sb.WriteByte(' ')
			sb.WriteString(s)
			sb.WriteByte(' ')
		} else {
			sb.WriteString(s)
		}
	}
	return sb.String()
}

// native is HTML-AAM's "accessible name computation" per element: the text
// alternatives HTML itself supplies.
func (c *nameCalc) native(n *Node, role string) (string, bool) {
	if n.ns != "" {
		for _, ch := range n.children {
			if ch.tag == "title" && ch.ns != "" {
				if s := collapse(ch.TextContent()); s != "" {
					return s, true
				}
			}
		}
		return "", false
	}
	switch n.tag {
	case "img", "area":
		if s := collapse(n.attr("alt")); s != "" {
			return s, true
		}
	case "input":
		t := inputType(n)
		switch t {
		case "image":
			if s := collapse(n.attr("alt")); s != "" {
				return s, true
			}
			if s := collapse(n.attr("value")); s != "" {
				return s, true
			}
			return "Submit", true
		case "button", "submit", "reset":
			if v, ok := n.props.get("value"); ok && strings.TrimSpace(v) != "" {
				return collapse(v), true
			}
			if s := collapse(n.attr("value")); s != "" {
				return s, true
			}
			if t == "submit" {
				return "Submit", true
			}
			if t == "reset" {
				return "Reset", true
			}
		default:
			if s := c.labels(n); s != "" {
				return s, true
			}
			if s := collapse(n.attr("placeholder")); s != "" && collapse(n.attr("title")) == "" {
				return s, true
			}
		}
	case "textarea", "select", "meter", "progress", "output":
		if s := c.labels(n); s != "" {
			return s, true
		}
		if s := collapse(n.attr("placeholder")); n.tag == "textarea" && s != "" && collapse(n.attr("title")) == "" {
			return s, true
		}
	case "button":
		if s := c.labels(n); s != "" {
			return s, true
		}
	case "fieldset":
		for _, ch := range n.children {
			if ch.tag == "legend" {
				if s := collapse(c.content(ch, false)); s != "" {
					return s, true
				}
				break
			}
		}
	case "table":
		for _, ch := range n.children {
			if ch.tag == "caption" {
				if s := collapse(c.content(ch, false)); s != "" {
					return s, true
				}
				break
			}
		}
	case "figure":
		for _, ch := range n.children {
			if ch.tag == "figcaption" {
				if s := collapse(c.content(ch, false)); s != "" {
					return s, true
				}
				break
			}
		}
	case "optgroup", "option":
		if s := collapse(n.attr("label")); s != "" {
			return s, true
		}
	}
	return "", false
}

// labels returns the names contributed by the label elements of a labelable
// element: those whose for names its id, and its label ancestor.
func (c *nameCalc) labels(n *Node) string {
	d := c.d
	var parts []string
	id := n.attr("id")
	for x := range d.root.Descendants() {
		if x.tag != "label" {
			continue
		}
		match := false
		if f, ok := x.attrs.get("for"); ok {
			match = id != "" && f == id
		} else if x.Contains(n) && d.labelControl(x) == n {
			match = true
		}
		if match {
			// The control itself inside its label contributes its embedded
			// value only when it is not the one being named.
			parts = append(parts, collapse(c.labelContent(x, n)))
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func (c *nameCalc) labelContent(l, target *Node) string {
	var sb strings.Builder
	for _, ch := range l.children {
		if ch == target || ch.Contains(target) {
			continue
		}
		s := c.name(ch, false, true, true)
		if ch.tag != "" && !inlineTags[ch.tag] {
			sb.WriteString(" " + s + " ")
		} else {
			sb.WriteString(s)
		}
	}
	return sb.String()
}

// Accessible returns role, name, description and states of n.
func (d *Document) Accessible(n *Node) Accessible {
	return Accessible{Role: d.Role(n), Name: d.AccessibleName(n), Description: d.AccessibleDescription(n), States: d.States(n)}
}

// AccessibilityTree returns the document's accessibility tree: elements
// excluded as hidden are dropped with their subtrees, elements with the
// generic, none or presentation role or no role are replaced by their
// children, text is not a node. Names are computed for every node, so the
// call is for tests and tools, not for per-frame use.
func (d *Document) AccessibilityTree() []*AXNode { return d.axChildren(d.root) }

func (d *Document) axChildren(p *Node) []*AXNode {
	var out []*AXNode
	for _, ch := range p.children {
		if ch.tag == "" {
			continue
		}
		if d.IsHidden(ch) {
			continue
		}
		role := d.Role(ch)
		switch role {
		case "", "generic", "none", "presentation":
			out = append(out, d.axChildren(ch)...)
			continue
		}
		out = append(out, &AXNode{Node: ch, Accessible: d.Accessible(ch), Children: d.axChildren(ch)})
	}
	return out
}

// FindByRole returns the elements, in document order, whose role is role and,
// when name is not empty, whose accessible name equals it. Hidden elements are
// skipped.
func (d *Document) FindByRole(role, name string) []*Node {
	var out []*Node
	for n := range d.Elements() {
		if d.Role(n) != role || d.IsHidden(n) {
			continue
		}
		if name != "" && d.AccessibleName(n) != name {
			continue
		}
		out = append(out, n)
	}
	return out
}

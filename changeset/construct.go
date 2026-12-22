package changeset

import "strconv"

// The constructors below build one [Change] of each kind, naming the fields
// the kind uses, so code that writes change sets by hand does not have to
// remember which of Node, Other, Before, Name and Value mean what for it.

// NewCreateElement returns a [CreateElement] change: node is the new id and
// tag the lower-case tag.
func NewCreateElement(node NodeID, tag string) Change {
	return Change{Kind: CreateElement, Node: node, Name: tag}
}

// NewCreateElementNS returns a [CreateElementNS] change: an element in
// namespace ns with the local name name, case kept.
func NewCreateElementNS(node NodeID, ns, name string) Change {
	return Change{Kind: CreateElementNS, Node: node, Name: name, Value: ns}
}

// NewCreateText returns a [CreateText] change.
func NewCreateText(node NodeID, data string) Change {
	return Change{Kind: CreateText, Node: node, Value: data}
}

// NewInsert returns an [Insert] change: child goes into parent before the
// sibling before, or at the end when before is 0.
func NewInsert(parent, child, before NodeID) Change {
	return Change{Kind: Insert, Node: parent, Other: child, Before: before}
}

// NewMove returns a [Move] change, with the arguments of [NewInsert].
func NewMove(parent, child, before NodeID) Change {
	return Change{Kind: Move, Node: parent, Other: child, Before: before}
}

// NewRemove returns a [Remove] change.
func NewRemove(node NodeID) Change { return Change{Kind: Remove, Node: node} }

// NewSetAttribute returns a [SetAttribute] change.
func NewSetAttribute(node NodeID, name, value string) Change {
	return Change{Kind: SetAttribute, Node: node, Name: name, Value: value}
}

// NewRemoveAttribute returns a [RemoveAttribute] change.
func NewRemoveAttribute(node NodeID, name string) Change {
	return Change{Kind: RemoveAttribute, Node: node, Name: name}
}

// NewSetText returns a [SetText] change.
func NewSetText(node NodeID, data string) Change {
	return Change{Kind: SetText, Node: node, Value: data}
}

// NewAddClass returns an [AddClass] change.
func NewAddClass(node NodeID, class string) Change {
	return Change{Kind: AddClass, Node: node, Name: class}
}

// NewRemoveClass returns a [RemoveClass] change.
func NewRemoveClass(node NodeID, class string) Change {
	return Change{Kind: RemoveClass, Node: node, Name: class}
}

// NewSetStyle returns a [SetStyle] change.
func NewSetStyle(node NodeID, property, value string) Change {
	return Change{Kind: SetStyle, Node: node, Name: property, Value: value}
}

// NewRemoveStyle returns a [RemoveStyle] change.
func NewRemoveStyle(node NodeID, property string) Change {
	return Change{Kind: RemoveStyle, Node: node, Name: property}
}

// NewSetProperty returns a [SetProperty] change.
func NewSetProperty(node NodeID, name, value string) Change {
	return Change{Kind: SetProperty, Node: node, Name: name, Value: value}
}

// NewAddListener returns an [AddListener] change for events of DOM type typ.
func NewAddListener(node NodeID, typ string) Change {
	return Change{Kind: AddListener, Node: node, Name: typ}
}

// NewRemoveListener returns a [RemoveListener] change.
func NewRemoveListener(node NodeID, typ string) Change {
	return Change{Kind: RemoveListener, Node: node, Name: typ}
}

// NewAddStyleSheet returns an [AddStyleSheet] change: css is added once per key.
func NewAddStyleSheet(key, css string) Change {
	return Change{Kind: AddStyleSheet, Name: key, Value: css}
}

// NewFocus returns a [Focus] change.
func NewFocus(node NodeID) Change { return Change{Kind: Focus, Node: node} }

// NewScrollIntoView returns a [ScrollIntoView] change: block and inline are
// CSSOM View alignments ("start", "center", "end" or "nearest").
func NewScrollIntoView(node NodeID, block, inline string, b ScrollBehavior) Change {
	return Change{Kind: ScrollIntoView, Node: node, Name: block, Value: inline, Other: NodeID(b)}
}

// NewScrollTo returns a [ScrollTo] change. left and top are CSS px as decimal
// text; an empty one leaves that axis where it is.
func NewScrollTo(node NodeID, left, top string, b ScrollBehavior) Change {
	return Change{Kind: ScrollTo, Node: node, Name: left, Value: top, Other: NodeID(b)}
}

// NewScrollBy returns a [ScrollBy] change; an empty offset is 0.
func NewScrollBy(node NodeID, dx, dy string, b ScrollBehavior) Change {
	return Change{Kind: ScrollBy, Node: node, Name: dx, Value: dy, Other: NodeID(b)}
}

// NewSetPropertyNull returns a [SetProperty] change that sets the property to
// null (version 4: its set has [Change.MinVersion] [VersionTyped]); Value is the text "null".
func NewSetPropertyNull(node NodeID, name string) Change {
	return Change{Kind: SetProperty, Node: node, Name: name, Value: "null", ValueKind: ValueNull}
}

// NewSetPropertyText returns a [SetProperty] change that sets the property to a
// string (version 4).
func NewSetPropertyText(node NodeID, name, value string) Change {
	return Change{Kind: SetProperty, Node: node, Name: name, Value: value, ValueKind: ValueText}
}

// NewSetPropertyBool returns a [SetProperty] change that sets the property to a
// boolean (version 4).
func NewSetPropertyBool(node NodeID, name string, value bool) Change {
	if value {
		return Change{Kind: SetProperty, Node: node, Name: name, Value: "true", ValueKind: ValueBool, Number: 1}
	}
	return Change{Kind: SetProperty, Node: node, Name: name, Value: "false", ValueKind: ValueBool}
}

// NewSetPropertyNumber returns a [SetProperty] change that sets the property to
// a number (version 4); Value is its text form, [FormatNumber].
func NewSetPropertyNumber(node NodeID, name string, value float64) Change {
	return Change{Kind: SetProperty, Node: node, Name: name, Value: FormatNumber(value), ValueKind: ValueNumber, Number: value}
}

// NewShowModal returns a [ShowModal] change.
func NewShowModal(dialog NodeID) Change { return Change{Kind: ShowModal, Node: dialog} }

// NewShowDialog returns a [ShowDialog] change.
func NewShowDialog(dialog NodeID) Change { return Change{Kind: ShowDialog, Node: dialog} }

// NewCloseDialog returns a [CloseDialog] change that leaves the return value.
func NewCloseDialog(dialog NodeID) Change { return Change{Kind: CloseDialog, Node: dialog} }

// NewCloseDialogValue returns a [CloseDialog] change that sets the return
// value.
func NewCloseDialogValue(dialog NodeID, returnValue string) Change {
	return Change{Kind: CloseDialog, Node: dialog, Value: returnValue, ValueKind: ValueText}
}

// NewShowPopover returns a [ShowPopover] change.
func NewShowPopover(node NodeID) Change { return Change{Kind: ShowPopover, Node: node} }

// NewHidePopover returns a [HidePopover] change.
func NewHidePopover(node NodeID) Change { return Change{Kind: HidePopover, Node: node} }

// NewTogglePopover returns a [TogglePopover] change with no force argument.
func NewTogglePopover(node NodeID) Change { return Change{Kind: TogglePopover, Node: node} }

// NewForcePopover returns a [TogglePopover] change whose force argument is
// open: it only shows the popover, or only hides it.
func NewForcePopover(node NodeID, open bool) Change {
	return Change{Kind: TogglePopover, Node: node, Value: strconv.FormatBool(open)}
}

// NewRequestFullscreen returns a [RequestFullscreen] change.
func NewRequestFullscreen(node NodeID) Change { return Change{Kind: RequestFullscreen, Node: node} }

// NewExitFullscreen returns an [ExitFullscreen] change.
func NewExitFullscreen() Change { return Change{Kind: ExitFullscreen} }

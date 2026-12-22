package changeset

// ElementState is what a document knows of an element's dialog, popover and
// fullscreen state (HTML, the dialog element and the popover attribute;
// Fullscreen API).
type ElementState struct {
	Connected  bool // the element is in the document
	IsDialog   bool // it is an HTML dialog element
	DialogOpen bool // the dialog has the open attribute
	Modal      bool // the dialog was shown with showModal
	// Popover is the state of the popover attribute: "auto", "manual",
	// "hint", or "" for an element without it.
	Popover     string
	PopoverOpen bool   // the popover is showing
	ReturnValue string // the dialog's returnValue
	Fullscreen  bool   // the element is the fullscreen element
}

// ElementStates is the optional interface of a [Queries] that tracks the state
// of dialogs, popovers and fullscreen. With it the component runtime reports
// the errors HTML lists and records no command that would change nothing;
// without it every command is recorded unchecked.
type ElementStates interface {
	// ElementState reports the state of element n as of the last applied
	// set; ok is false for a node the document does not know or that is not
	// an element.
	ElementState(n NodeID) (s ElementState, ok bool)
}

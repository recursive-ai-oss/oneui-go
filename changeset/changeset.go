package changeset

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

// Version is the protocol version a sink written before typed property values
// speaks. Version 2 added [CreateElementNS] and [Focus], version 3 the scroll
// kinds. A later version accepts every earlier one, and a set carries the lowest
// version that can express its changes ([ChangeSet.MinVersion]), so a sink of
// your own compares a set's version with the highest it implements, using one of
// these named constants, and refuses a higher one.
const Version = 3

// VersionTyped is the protocol version that adds typed property values: a
// [SetProperty] may carry a [ValueKind] and a number (see [Change.ValueKind]).
const VersionTyped = 4

// VersionGlobal is the protocol version that adds window and document
// listeners: [AddListener] and [RemoveListener] may name [WindowNode] or
// [DocumentNode].
const VersionGlobal = 5

// VersionTopLayer is the protocol version that adds dialogs, popovers and
// fullscreen: [ShowModal] to [ExitFullscreen].
const VersionTopLayer = 6

// MaxVersion is the highest version a sink written for release 1.1 of this
// module understands.
//
// Deprecated: compare with the version the sink implements ([VersionTyped],
// [VersionGlobal], [VersionTopLayer]). The value is frozen so that such a sink
// refuses a newer set with its own error instead of failing on a kind it does
// not know.
const MaxVersion = VersionTyped

// latest is the highest version this package encodes, decodes and checks.
const latest = VersionTopLayer

// WindowNode and DocumentNode name the page's window and document in a
// listener change and in the events dispatched back for it. They are no nodes:
// no other change may use them, and a producer never allocates them. The JSON
// encoding writes them as -1 and -2; the binary form writes their uint32 values.
// A listener on either is on no node, so no [Remove] ends it.
const (
	WindowNode   NodeID = math.MaxUint32
	DocumentNode NodeID = math.MaxUint32 - 1
)

// Root is the id of the container the sink owns. Top-level components are
// inserted into it.
const Root NodeID = 1

// FirstID is the first id a producer allocates, 2: 0 means "none" and 1 is
// [Root], which the sink owns.
const FirstID NodeID = 2

// SVGNamespace is the namespace URI [CreateElementNS] carries for elements
// inside an <svg> template.
const SVGNamespace = "http://www.w3.org/2000/svg"

// HTMLNamespace is the namespace of elements made by [CreateElement].
const HTMLNamespace = "http://www.w3.org/1999/xhtml"

// NodeID names a node of the document. Zero means "none".
type NodeID uint32

// Kind is the type of one [Change]. The numeric values are part of the binary
// encoding and never change.
type Kind uint8

// The change kinds. The comment on each names the fields it uses; a field a
// kind does not use is zero or empty.
const (
	// CreateElement: Node is the new id, Name the lower-case tag.
	CreateElement Kind = iota
	// CreateText: Node is the new id, Value the data.
	CreateText
	// Insert: Node is the parent, Other the detached child, Before a
	// sibling or 0 to append.
	Insert
	// Move is Insert for a node already in the tree; identity and
	// listeners are kept.
	Move
	// Remove destroys Node's subtree and its listeners.
	Remove
	// SetAttribute sets Name to Value on Node. Name "class" replaces the
	// whole class list.
	SetAttribute
	// RemoveAttribute removes Name from Node.
	RemoveAttribute
	// SetText sets the data of text node Node to Value.
	SetText
	// AddClass adds class Name to Node.
	AddClass
	// RemoveClass removes class Name from Node.
	RemoveClass
	// SetStyle sets inline style property Name (or a --custom property) to
	// Value.
	SetStyle
	// RemoveStyle removes inline style property Name.
	RemoveStyle
	// SetProperty sets the DOM property Name ("value", "checked") to Value
	// as text; "checked" uses "true" and "false". In a set of version 4 it
	// may also carry a [ValueKind] and a Number, so a script host sets a
	// boolean, a number or null instead of text.
	SetProperty
	// AddListener asks the sink to report events of DOM type Name on Node.
	AddListener
	// RemoveListener stops reports of events of type Name on Node.
	RemoveListener
	// AddStyleSheet adds the style sheet keyed Name once; Value is the CSS
	// text for the whole document.
	AddStyleSheet
	// CreateElementNS (version 2) creates a detached element in namespace
	// Value with local name Name, case kept.
	CreateElementNS
	// Focus (version 2) focuses Node once the whole set has been applied.
	Focus
	// ScrollIntoView (version 3): Node is the element, Name the block
	// alignment, Value the inline alignment, Other the [ScrollBehavior].
	ScrollIntoView
	// ScrollTo (version 3): Node is the scroll container, Name the left and
	// Value the top position in CSS px as decimal text; an empty one leaves
	// that axis where it is. Other is the [ScrollBehavior].
	ScrollTo
	// ScrollBy (version 3): like ScrollTo with offsets; an empty one is 0.
	ScrollBy
	// ShowModal (version 6) is dialog.showModal() on Node.
	ShowModal
	// ShowDialog (version 6) is dialog.show() on Node.
	ShowDialog
	// CloseDialog (version 6) is dialog.close() on Node. When ValueKind is
	// [ValueText], Value is the return value to give it; when it is
	// [ValueNone] the dialog keeps the one it has.
	CloseDialog
	// ShowPopover (version 6) is Node.showPopover().
	ShowPopover
	// HidePopover (version 6) is Node.hidePopover().
	HidePopover
	// TogglePopover (version 6) is Node.togglePopover(); Value is "true" or
	// "false" for its force argument, or empty for none.
	TogglePopover
	// RequestFullscreen (version 6) is Node.requestFullscreen().
	RequestFullscreen
	// ExitFullscreen (version 6) is document.exitFullscreen(); it names no
	// node.
	ExitFullscreen

	kindCount
)

var kindNames = [kindCount]string{
	"CreateElement", "CreateText", "Insert", "Move", "Remove", "SetAttribute", "RemoveAttribute", "SetText",
	"AddClass", "RemoveClass", "SetStyle", "RemoveStyle", "SetProperty", "AddListener", "RemoveListener",
	"AddStyleSheet", "CreateElementNS", "Focus", "ScrollIntoView", "ScrollTo", "ScrollBy",
	"ShowModal", "ShowDialog", "CloseDialog", "ShowPopover", "HidePopover", "TogglePopover", "RequestFullscreen", "ExitFullscreen",
}

// String returns the kind's name as used in the JSON encoding, for example
// "SetAttribute".
func (k Kind) String() string {
	if k < kindCount {
		return kindNames[k]
	}
	return "Kind(" + strconv.Itoa(int(k)) + ")"
}

// ParseKind is the inverse of [Kind.String].
func ParseKind(s string) (Kind, bool) {
	for i, n := range kindNames {
		if n == s {
			return Kind(i), true
		}
	}
	return 0, false
}

// Valid reports whether k is a kind of the current protocol.
func (k Kind) Valid() bool { return k < kindCount }

// MinVersion is the protocol version that introduced the kind.
func (k Kind) MinVersion() int {
	switch {
	case k >= ShowModal:
		return VersionTopLayer
	case k >= ScrollIntoView:
		return 3
	case k >= CreateElementNS:
		return 2
	}
	return 1
}

// field bits: which fields of a Change a kind uses.
const (
	fNode = 1 << iota
	fOther
	fBefore
	fName
	fValue
)

var kindFields = [kindCount]uint8{
	CreateElement:   fNode | fName,
	CreateText:      fNode | fValue,
	Insert:          fNode | fOther | fBefore,
	Move:            fNode | fOther | fBefore,
	Remove:          fNode,
	SetAttribute:    fNode | fName | fValue,
	RemoveAttribute: fNode | fName,
	SetText:         fNode | fValue,
	AddClass:        fNode | fName,
	RemoveClass:     fNode | fName,
	SetStyle:        fNode | fName | fValue,
	RemoveStyle:     fNode | fName,
	SetProperty:     fNode | fName | fValue,
	AddListener:     fNode | fName,
	RemoveListener:  fNode | fName,
	AddStyleSheet:   fName | fValue,
	CreateElementNS: fNode | fName | fValue,
	Focus:           fNode,
	ScrollIntoView:  fNode | fOther | fName | fValue,
	ScrollTo:        fNode | fOther | fName | fValue,
	ScrollBy:        fNode | fOther | fName | fValue,

	ShowModal:         fNode,
	ShowDialog:        fNode,
	CloseDialog:       fNode | fValue,
	ShowPopover:       fNode,
	HidePopover:       fNode,
	TogglePopover:     fNode | fValue,
	RequestFullscreen: fNode,
}

// ScrollBehavior is the value of Change.Other for the scroll kinds.
type ScrollBehavior uint8

// The scroll behaviors of CSSOM View's ScrollBehavior.
const (
	// BehaviorAuto follows the container's CSS scroll-behavior.
	BehaviorAuto ScrollBehavior = iota
	// BehaviorInstant jumps.
	BehaviorInstant
	// BehaviorSmooth animates where the sink can and jumps where it cannot.
	BehaviorSmooth
)

// ValueKind says what type a [SetProperty] value has, so a script host can set
// `false`, `3` or `null` instead of text (protocol version 4).
type ValueKind uint8

// The value kinds. [ValueNone] is the zero value and the only one before
// version 4.
const (
	// ValueNone: Value is text; the host decides how to read it. It is what
	// producers before version 4 wrote, and what the form properties
	// "value" and "checked" use.
	ValueNone ValueKind = iota
	// ValueNull: the property is set to null; Value is the text "null".
	ValueNull
	// ValueText: Value is a string the host sets as is.
	ValueText
	// ValueBool: Value is "true" or "false", Number is 1 or 0, and the host
	// sets a boolean. The wire name of the kind is "Boolean".
	ValueBool
	// ValueNumber: the host sets the number in [Change.Number]. Value is its
	// text form, [FormatNumber]; decoders derive it, so the two never differ.
	ValueNumber

	valueKindCount
)

var valueKindNames = [valueKindCount]string{"None", "Null", "Text", "Boolean", "Number"}

// String returns the kind's name as used in the JSON encoding ("Number").
func (k ValueKind) String() string {
	if k < valueKindCount {
		return valueKindNames[k]
	}
	return "ValueKind(" + strconv.Itoa(int(k)) + ")"
}

// Valid reports whether k is one of the five value kinds.
func (k ValueKind) Valid() bool { return k < valueKindCount }

// FormatNumber is the text form of a number in a [SetProperty] Value: the
// shortest decimal that reads back as the same double, written as JavaScript's
// Number-to-string does ("5", "0.5", "1e+21", "NaN", "Infinity").
func FormatNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	if a := math.Abs(f); a >= 1e21 || a < 1e-6 {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// Change is one mutation. Which fields are meaningful depends on Kind (see the
// constants). Fields a kind does not use are ignored by the encoders.
type Change struct {
	Kind   Kind
	Node   NodeID
	Other  NodeID // Insert and Move: the child. Scroll kinds: the [ScrollBehavior].
	Before NodeID
	Name   string
	Value  string
	// ValueKind (version 4, [SetProperty] only) is the type of the value. A
	// sink that does not read it sets Value as text, as before. A change with
	// a ValueKind other than [ValueNone] belongs in a set of at least
	// [VersionTyped] ([Change.MinVersion]); the reference document's Apply refuses it in
	// an older set, and the encoders leave the typed members out of one (see
	// [ChangeSet.Check]).
	ValueKind ValueKind
	// Number (version 4, [SetProperty] only) is the value of a [ValueNumber]
	// change and 1 or 0 for a [ValueBool] one; it is zero for every other kind.
	// Value always holds the text form, so a sink that ignores the typed
	// members sets the same value. Number may be NaN, and a NaN is not equal to
	// itself, so a Change holding one is not == to its copy: compare
	// [FormatNumber] of the numbers instead.
	Number float64
}

// MinVersion is the lowest protocol version that can express c: [VersionTyped]
// for a [SetProperty] with a [ValueKind] other than [ValueNone], otherwise the
// version of its [Kind]. A producer stamps a set with the highest MinVersion of
// its changes ([ChangeSet.MinVersion]).
func (c Change) MinVersion() int {
	if (c.Kind == AddListener || c.Kind == RemoveListener) && c.Node >= DocumentNode {
		return VersionGlobal
	}
	if c.Kind == SetProperty && c.ValueKind != ValueNone {
		return VersionTyped
	}
	return c.Kind.MinVersion()
}

// CheckValue reports whether the typed members of c agree with each other: a
// known [ValueKind]; for [ValueNumber] a Value equal to [FormatNumber] of
// Number; for [ValueBool] a Value of "true" or "false" and the matching Number
// (1 or 0); for [ValueNull] the Value "null"; for [ValueText] a Number of 0.
// It returns nil for every change that is not a [SetProperty] with a ValueKind.
// The constructors build changes that pass; the decoders and
// the reference document's Apply apply the same check, because two sinks reading one
// change must get one value.
func (c Change) CheckValue() error {
	if c.Kind == CloseDialog {
		if c.ValueKind == ValueText || (c.ValueKind == ValueNone && c.Value == "") {
			return nil
		}
		return errors.New("a dialog's return value has ValueKind Text, and there is none without it")
	}
	if c.Kind != SetProperty || c.ValueKind == ValueNone {
		return nil
	}
	switch c.ValueKind {
	case ValueNull:
		if c.Value != "null" || c.Number != 0 {
			return errors.New(`a null value carries the text "null" and Number 0`)
		}
	case ValueText:
		if c.Number != 0 {
			return errors.New("a text value carries Number 0")
		}
	case ValueBool:
		if (c.Value != "true" || c.Number != 1) && (c.Value != "false" || c.Number != 0) {
			return errors.New(`a boolean value is "true" with Number 1 or "false" with Number 0`)
		}
	case ValueNumber:
		if c.Value != FormatNumber(c.Number) {
			return errors.New("a number value carries the text form of Number")
		}
	default:
		return fmt.Errorf("unknown value kind %d", uint8(c.ValueKind))
	}
	return nil
}

// Behavior returns Other as a typed scroll behavior, for the scroll kinds. The
// constructors [NewScrollIntoView], [NewScrollTo] and [NewScrollBy] set it from
// a [ScrollBehavior]; Other holds it because the wire form has no extra field.
func (c Change) Behavior() ScrollBehavior { return ScrollBehavior(c.Other) }

// ChangeSet is the changes of one batch. A sink applies the set atomically.
type ChangeSet struct {
	Version  int    // protocol version of the set, 1 to [VersionTopLayer]
	Sequence uint64 // 1, 2, 3, ... per producer
	Changes  []Change
}

// MinVersion is the lowest protocol version that can express every change of
// cs, 1 for an empty set. A producer that builds sets by hand stamps
// ChangeSet{Version: changes.MinVersion()}, as the oneui Context does, so a sink
// of an older version keeps working until a set needs more.
func (cs ChangeSet) MinVersion() int {
	v := 1
	for i := range cs.Changes {
		v = max(v, cs.Changes[i].MinVersion())
	}
	return v
}

// Check reports what the encoders would not carry faithfully: a version
// outside 1 to [VersionTopLayer], a change that needs a newer version than the set
// has (a window or document listener in a set below [VersionGlobal], or a typed
// [SetProperty] in a set below [VersionTyped], whose typed members the encoders
// leave out, so a sink would set text), and a typed change whose members
// disagree ([Change.CheckValue]). The error wraps [ErrChangeSet]. The
// Append methods cannot return an error, so a producer that builds sets by
// hand calls Check; [ChangeSet.MarshalJSON] makes the same checks of the changes.
func (cs ChangeSet) Check() error {
	if cs.Version < 1 || cs.Version > latest {
		return &Error{Sequence: cs.Sequence, Index: -1, Msg: fmt.Sprintf("version %d is not 1 to %d", cs.Version, latest)}
	}
	return cs.checkTyped()
}

// checkTyped is the part of [ChangeSet.Check] about typed property values.
func (cs ChangeSet) checkTyped() error {
	for i := range cs.Changes {
		c := &cs.Changes[i]
		if c.MinVersion() > cs.Version {
			return &Error{Sequence: cs.Sequence, Index: i, Kind: c.Kind, Msg: fmt.Sprintf("needs version %d, the set is version %d", c.MinVersion(), cs.Version)}
		}
		if err := c.CheckValue(); err != nil {
			return &Error{Sequence: cs.Sequence, Index: i, Kind: c.Kind, Msg: err.Error()}
		}
	}
	return nil
}

// Sink is a document that applies change sets. Apply must not retain the
// Changes slice after it returns: the producer reuses it.
//
// A sink returns an error wrapping [ErrChangeSet] for a change naming a missing
// node, a cycle, an element where text is expected and the like. Events a sink
// raises while applying (focus changes, for instance) must be delivered after
// Apply has returned, never from inside it: a sink is not re-entered.
type Sink interface {
	Apply(cs ChangeSet) error
}

// Dispatcher receives events from a sink. The producer's context implements
// it. A sink calls Dispatch once for each node on an event's path that has a
// listener of that type (target first, then ancestors for bubbling events)
// and stops when the event's propagation is stopped.
type Dispatcher interface {
	Dispatch(node NodeID, ev *Event)
}

// Errors.
var (
	// ErrChangeSet is wrapped by every error a sink reports for a change
	// set it cannot apply (see [Sink]).
	ErrChangeSet = errors.New("changeset: invalid change set")
	// ErrMalformed is wrapped by every decode error: the bytes are not an
	// encoded change set, or exceed the decoder's [Limits].
	ErrMalformed = errors.New("changeset: malformed input")
)

// Error is a protocol violation found while applying or checking a set.
type Error struct {
	Sequence uint64 // sequence of the set
	Index    int    // index of the offending change, or -1 for the set itself
	Kind     Kind   // kind of the offending change
	Msg      string
}

// Error implements error.
func (e *Error) Error() string {
	if e.Index < 0 {
		return fmt.Sprintf("changeset: set %d: %s", e.Sequence, e.Msg)
	}
	return fmt.Sprintf("changeset: set %d, change %d (%s): %s", e.Sequence, e.Index, e.Kind, e.Msg)
}

// Unwrap returns [ErrChangeSet].
func (e *Error) Unwrap() error { return ErrChangeSet }

// Limits bound what a decoder accepts. The zero value means [DefaultLimits].
type Limits struct {
	MaxBytes   int // encoded size of one set
	MaxChanges int // changes per set
	MaxString  int // bytes of one Name or Value
}

// DefaultLimits are used when a decoder gets the zero [Limits]: 64 MiB per
// set, 1,000,000 changes, 16 MiB per string.
var DefaultLimits = Limits{MaxBytes: 64 << 20, MaxChanges: 1_000_000, MaxString: 16 << 20}

func (l Limits) orDefault() Limits {
	if l == (Limits{}) {
		return DefaultLimits
	}
	if l.MaxBytes <= 0 {
		l.MaxBytes = DefaultLimits.MaxBytes
	}
	if l.MaxChanges <= 0 {
		l.MaxChanges = DefaultLimits.MaxChanges
	}
	if l.MaxString <= 0 {
		l.MaxString = DefaultLimits.MaxString
	}
	return l
}

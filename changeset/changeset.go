// Package changeset defines the change-set protocol (version 3): the
// backend-neutral stream of document mutations that components write and a
// sink (the reference DOM, a native document or the browser) applies, together
// with the events a sink reports back.
//
// A [ChangeSet] is applied atomically and in order. Node ids are allocated by
// the producer, start at 2 and are never reused; [Root] (1) is the container
// the sink owns. A node is created detached before anything mentions it, and
// an [Insert] of a subtree always comes after the creation of every node in it.
//
// Two encodings are provided: JSON (the shape used across the OneApp conformance
// kit and by bridges, see [ChangeSet.MarshalJSON]) and a compact binary form
// ([ChangeSet.AppendBinary], [DecodeBinary]). Both decoders treat their input
// as untrusted: sizes, counts and string lengths are bounded by [Limits] and a
// malformed input is an error wrapping [ErrMalformed], never a panic.
//
// # Concurrency
//
// The encoders and decoders keep no state and may be used from many goroutines
// at once. A [ChangeSet] is a plain value: share it read-only or copy it. A
// [Sink] is single-goroutine unless its documentation says otherwise.
//
// # Writing a change set by hand
//
// Build the changes with the New constructors, one per kind:
//
//	cs := changeset.ChangeSet{Version: changeset.Version, Sequence: 1, Changes: []changeset.Change{
//		changeset.NewCreateElement(2, "p"),
//		changeset.NewSetText(3, "hi"),
//	}}
package changeset

import (
	"errors"
	"fmt"
	"strconv"
)

// Version is the protocol version this package produces and the highest it
// accepts. Version 2 added [CreateElementNS] and [Focus]; version 3 added the
// scroll kinds. Every earlier kind keeps its meaning and encoding, so a sink
// that implements version 3 also accepts versions 1 and 2.
const Version = 3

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
	// as text; "checked" uses "true" and "false".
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

	kindCount
)

var kindNames = [kindCount]string{
	"CreateElement", "CreateText", "Insert", "Move", "Remove", "SetAttribute", "RemoveAttribute", "SetText",
	"AddClass", "RemoveClass", "SetStyle", "RemoveStyle", "SetProperty", "AddListener", "RemoveListener",
	"AddStyleSheet", "CreateElementNS", "Focus", "ScrollIntoView", "ScrollTo", "ScrollBy",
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

// Valid reports whether k is a kind of protocol version 3.
func (k Kind) Valid() bool { return k < kindCount }

// MinVersion is the protocol version that introduced the kind.
func (k Kind) MinVersion() int {
	switch {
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

// Change is one mutation. Which fields are meaningful depends on Kind (see the
// constants). Fields a kind does not use are ignored by the encoders.
type Change struct {
	Kind   Kind
	Node   NodeID
	Other  NodeID // Insert and Move: the child. Scroll kinds: the [ScrollBehavior].
	Before NodeID
	Name   string
	Value  string
}

// Behavior returns Other as a typed scroll behavior, for the scroll kinds. The
// constructors [NewScrollIntoView], [NewScrollTo] and [NewScrollBy] set it from
// a [ScrollBehavior]; Other holds it because the wire form has no extra field.
func (c Change) Behavior() ScrollBehavior { return ScrollBehavior(c.Other) }

// ChangeSet is the changes of one batch. A sink applies the set atomically.
type ChangeSet struct {
	Version  int    // protocol version of the set, 1 to [Version]
	Sequence uint64 // 1, 2, 3, ... per producer
	Changes  []Change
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

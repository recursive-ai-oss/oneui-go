// Package template parses OneUI component templates and scoped stylesheets.
//
// A template is HTML-like markup with three additions: {expr} bindings in
// text and attribute values, directive attributes (on:, bind:, class:,
// style:) and control blocks written as <template if|each|slot> elements.
// The parser checks only the shape of the text. It finds the matching end of
// every {...} by lexing Go strings, runes and nested braces, but it does not
// parse the Go inside; package gen does that against the component's source.
//
// Every node records where it started as a line and a column. Lines and
// columns are 1-based and columns count Unicode code points, so a position
// stays the same however the file is encoded.
//
// Parse never panics and never allocates more than a small multiple of the
// source length: both the source size and the element depth are bounded
// (see Limits).
package template

import "fmt"

// Pos is a position in a source file.
type Pos struct {
	Offset int // byte offset from the start of the file
	Line   int // 1-based line
	Col    int // 1-based column in code points
}

// String formats the position as line:col.
func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

// Limits bound untrusted input. A template over MaxSource bytes or deeper
// than MaxDepth elements is refused with an OUI0004 error.
const (
	MaxSource = 4 << 20
	MaxDepth  = 256
)

// Error is a diagnostic found while parsing. ID is an OUI identifier such as
// "OUI0004".
type Error struct {
	Pos Pos
	ID  string
	Msg string
}

// Error implements error.
func (e *Error) Error() string { return fmt.Sprintf("%s: %s: %s", e.Pos, e.ID, e.Msg) }

// Expr is one {expression} binding. Src is the text between the braces,
// without the braces; Start is the position of its first character and Close
// the position of the closing brace.
type Expr struct {
	Src   string
	Start Pos
	Open  Pos
	Close Pos
}

// Part is a piece of text or of an attribute value: either literal text
// (Expr is nil) or a binding.
type Part struct {
	Lit  string
	Expr *Expr
}

// Node is an Element or a Text.
type Node interface{ nodePos() Pos }

// Text is a run of text between tags, split into literal and bound parts.
// Whitespace has already been normalised (see Parse).
type Text struct {
	Pos   Pos
	Parts []Part
}

func (t *Text) nodePos() Pos { return t.Pos }

// Attr is one attribute. Value is nil when the attribute is written without
// a value (`disabled`). Quoted records the quote character, or 0.
type Attr struct {
	Name     string
	Pos      Pos // start of the name
	HasValue bool
	Value    []Part
	ValuePos Pos // start of the value, after any opening quote
	Quote    byte
}

// Element is a tag with its attributes and children.
type Element struct {
	Tag         string // as written, case kept
	Pos         Pos    // the '<'
	Attrs       []Attr
	Children    []Node
	SelfClosing bool // written <x />
	Void        bool // an HTML void element (no end tag)
}

func (e *Element) nodePos() Pos { return e.Pos }

// Attr returns the attribute called name.
func (e *Element) Attr(name string) (*Attr, bool) {
	for i := range e.Attrs {
		if e.Attrs[i].Name == name {
			return &e.Attrs[i], true
		}
	}
	return nil, false
}

// Template is a parsed template file.
type Template struct {
	Children []Node
}

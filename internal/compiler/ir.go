package compiler

import (
	"go/ast"
	"go/token"

	"recursiveai.org/go/oneui/template"
)

// The IR is what the checker hands the emitter: the template with every
// expression parsed and typed, every name resolved and every binding's
// dependencies known.

// Use says what an identifier in an expression resolved to.
type Use int

// The things an identifier can resolve to.
const (
	UseField    Use = iota // a field of the component
	UseRow                 // an `each` item or index variable
	UseMethod              // a method of the component
	UseConst               // a package-level constant
	UseEvent               // the event variable e in a handler statement
	UseLocal               // a name declared inside a callback
	UseComputed            // a method with no parameters and one result, read like a field
)

// Expr is one parsed and typed {expression}.
type Expr struct {
	Src   string
	Node  ast.Expr
	Fset  *token.FileSet
	Type  *Type
	Start template.Pos
	Deps  uint64          // bit set of the state and param fields read
	Other bool            // reads a plain member or calls a method: re-checked after every change
	Rows  map[string]bool // row variables read
	Uses  map[*ast.Ident]Use
	// Imports lists standard-library packages the expression needs.
	Imports map[string]bool
}

// Stmts is the body of an event handler or callback written inline.
type Stmts struct {
	Pos     template.Pos // where the statements start in the template
	Fset    *token.FileSet
	Src     string
	List    []ast.Stmt
	Uses    map[*ast.Ident]Use
	Writes  map[ast.Stmt]*Write // assignments to state
	Imports map[string]bool
	Rows    map[string]bool
}

// Write is an assignment to state inside a handler.
type Write struct {
	Field *Field
	// Mutates is true when the assignment changes part of the value in place (an element of a list).
	Mutates bool
}

// Item is a node of the compiled template.
type Item interface{ isItem() }

// Block is a list of items.
type Block []Item

// StaticText is literal text.
type StaticText struct{ Text string }

// BoundText is text with at least one binding.
type BoundText struct{ Parts []IPart }

// IPart is a literal or a binding.
type IPart struct {
	Lit  string
	Expr *Expr
}

// Elem is an element.
type Elem struct {
	Tag     string
	SVG     bool
	Attrs   []*IAttr
	Classes []*ClassToggle
	Styles  []*StyleBind
	Listen  []*Listener
	Binds   []*TwoWay
	Ref     *Field
	RefExpr *Expr // ref="{item.Field}" in an each block: an ElementRef field of the row's item
	// Proxy is the typed description of a custom element, nil for every other element. TProps are
	// its properties set from markup and Subs the handlers of its events, in source order.
	Proxy    *Proxy
	TProps   []*TypedProp
	Subs     []*ProxySub
	Children Block
	Pos      template.Pos
	Scoped   bool
	// Forward marks the element with forward-attrs: it receives the attributes a caller writes on
	// the component's tag.
	Forward bool
}

// Global is a <window> or <document> element: listeners with no node of their own.
type Global struct {
	Document bool
	Listen   []*Listener
}

// TypedProp is a property of a typed custom element set from markup.
type TypedProp struct {
	Prop *ProxyProp
	// Static is true for a literal, whose value is Text, Bool or Number by the property's kind.
	Static bool
	Text   string
	Bool   bool
	Number float64
	// Expr is the one expression that gives the value, Parts the text and expressions of a string.
	Expr  *Expr
	Parts []IPart
}

// ProxySub is the handler of an event of a typed custom element.
type ProxySub struct {
	Event  *ProxyEvent
	Method *Method // nil for inline statements
	// Arg is true when the handler takes the event's argument.
	Arg    bool
	Inline *Stmts
}

// IAttr is an attribute, static when Expr and Parts are empty.
type IAttr struct {
	Name   string
	Static string
	Has    bool // written with a value
	Parts  []IPart
	// Bool is true when the whole value is one bool expression on a boolean attribute: present or absent.
	Bool bool
}

// ClassToggle is class:name="{cond}".
type ClassToggle struct {
	Name string
	Cond *Expr
}

// StyleBind is style:prop="{expr}".
type StyleBind struct {
	Prop string
	Expr *Expr
}

// StaticStyle is one property of a static style="..." attribute.
type StaticStyle struct{ Prop, Value string }

// Listener is on:event="Handler" or on:event="{statements}".
type Listener struct {
	Pos     template.Pos // the start of the attribute value
	Event   string
	Method  *Method // handler method, or nil for inline statements
	Payload bool    // the method takes the event
	Inline  *Stmts
}

// TwoWay is bind:value / bind:checked.
type TwoWay struct {
	Prop   string // value or checked
	Target *Expr
	Field  *Field // the state field assigned
	Event  string // input or change
	Kind   Kind   // type of the target
}

// If is a conditional chain.
type If struct {
	Branches []*Branch
	Else     Block
	HasElse  bool
}

// Branch is one if or else-if arm.
type Branch struct {
	Cond *Expr
	Body Block
}

// Each is a keyed list.
type Each struct {
	List  *Expr
	Item  string
	Index string
	Key   *Expr
	Elem  *Type
	Body  Block
}

// Child is a component used inside a template.
type Child struct {
	Comp   *Component
	Params []*ChildParam
	Slots  []*SlotFill
	// Forward holds the attributes and directives passed to the child's forward-attrs element,
	// checked against that element; nil when the caller passes none.
	Forward *Elem
	Pos     template.Pos
}

// ChildParam sets one parameter of a child component.
type ChildParam struct {
	Field *Field
	// Literal is the converted text of a literal value, valid when Expr is nil and Callback is nil.
	Literal  string
	Expr     *Expr
	Parts    []IPart // text and expressions mixed into a string parameter
	Callback *Stmts
	// CallbackArgs names the arguments of a callback that takes some, in order.
	CallbackArgs []string
}

// SlotFill is the content a parent passes into a named slot ("" is the default one).
type SlotFill struct {
	Name string
	Body Block
}

// Slot is a <slot> in a component's own template.
type Slot struct {
	Name     string
	Fallback Block
}

func (StaticText) isItem() {}
func (*BoundText) isItem() {}
func (*Elem) isItem()      {}
func (*If) isItem()        {}
func (*Each) isItem()      {}
func (*Child) isItem()     {}
func (*Global) isItem()    {}
func (*Slot) isItem()      {}

// ParseStaticStyle splits the text of a static style attribute into property and value pairs, in order.
func ParseStaticStyle(s string) [][2]string {
	decls, _ := parseStaticStyle(s)
	return decls
}

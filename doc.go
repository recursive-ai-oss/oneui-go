// Package oneui is the component runtime: it mounts components, tracks their
// state, routes events, runs timers and writes every mutation to a document as
// a stream of change sets ([recursiveai.org/go/oneui/changeset]).
//
// # The first minutes
//
// A component is a Go struct, an HTML template and optional scoped CSS:
//
//	// counter.go
//	//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate
//
//	type Counter struct {
//		oneui.Base
//		Count int `oneui:"state"`
//	}
//
//	func (c *Counter) Increment() { c.SetCount(c.Count + 1) }
//
//	<!-- Counter.html -->
//	<button on:click="Increment">Clicked {Count} times</button>
//
// Run go generate. The tool checks every name in the template against the
// struct (an unknown field is a build-time error with a file:line:col
// position) and writes Counter_oneui.go: the setters (SetCount) and the code
// that creates the nodes once and rewrites only the nodes bound to state that
// changed. The struct tags are `oneui:"state"` (a field the template reads and
// the setters keep current), `oneui:"param"` or `oneui:"param,required"` (state
// a parent sets); an untagged field is a read-only member.
//
// To test it, mount it in the reference document with package oneuitest. To
// run it in a browser, use package browser.
//
// # Two layers
//
// The low level is [Context]: allocate nodes, record changes, batch and commit
// them, add listeners, schedule timers, ask layout questions. It needs no
// templates; hand-written components and tools use it directly.
//
// The happy path is a component: a struct that embeds [Base] and implements
// [Component]. Generated Build creates the nodes once, state setters call
// [Base.Invalidate] with the state's bit, and Update rewrites only the nodes
// bound to the state that changed. Nothing is diffed and nothing is reflected.
//
// # What generated code calls
//
// Generated files call the runtime support in package rt, which is outside
// this module's compatibility promise (see its documentation); the calls into
// this package are the ones marked "For generated code" in their comments, in
// the order generated code uses them:
//
//   - A component embeds [Base] and implements [Component.Build] and
//     [Component.Update]. State lives in plain fields behind generated
//     setters; a setter that changes the value calls [Base.Invalidate](bit),
//     with bit < 64 numbering the component's state.
//   - Build(parent, before) creates elements with [Context.CreateElement] (or
//     CreateElementNS inside <svg>), sets static attributes, adds listeners
//     with [Context.AddListener], builds child nodes and components
//     ([Base.Mount]), inserts the finished subtree into parent before the
//     sibling before ([Append] places it last) and calls [Base.Adopt] for each
//     top-level node it inserted, so unmounting removes them.
//   - Update(dirty) runs when state bits are set: for each bit it writes the
//     nodes that read that state with SetText, SetAttribute, SetClass,
//     SetStyle and SetProperty, and reconciles each-blocks with [Rows].
//   - Element references are [ElementRef] fields bound with [ElementRef.Bind].
//   - Lifecycle: optional [Mounter] and [Disposer] methods.
//   - Timers: [Base.SetTimeout] and [Base.SetInterval]; they stop when the
//     component is unmounted.
//
// # Errors
//
// Errors are values. Everything that goes wrong at the wrong time wraps
// [ErrInvalidOperation]; test with errors.Is. A problem with no caller to
// return to (a sink refusing a set, an event for a node with no listener) goes
// to the [WithErrorHandler] function and is remembered for [Context.Err].
//
// # Threading
//
// A [Context], its components and the document they write to belong to one
// goroutine. Use [Loop] to give them one and [Loop.Post] to call in from
// others.
package oneui

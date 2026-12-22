// Package oneui makes components for Go from an HTML template and a struct. The
// oneui generate tool compiles a template into plain Go that rewrites only the
// nodes bound to the state that changed, and this package is the runtime that
// mounts components, tracks their state, routes events, runs timers and writes
// every mutation as a stream of change sets ([recursiveai.org/go/oneui/changeset])
// that the browser, a test or any other backend can apply.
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
//   - Element references are [ElementRef] fields bound with [ElementRef.Bind];
//     a typed element's are [ProxyRef] fields.
//   - A property of a typed custom element is written with
//     [Context.SetPropertyText], [Context.SetPropertyBool],
//     [Context.SetPropertyNumber] and [Context.SetPropertyNull].
//   - Lifecycle: optional [Mounter] and [Disposer] methods.
//   - Timers: [Base.SetTimeout] and [Base.SetInterval]; they stop when the
//     component is unmounted.
//
// # Typed custom elements
//
// A custom element a template uses (<x-player>) is unchecked unless a Go
// struct, a proxy, describes it. `oneui generate` then checks the element at
// build time: its properties and their types (OUI0081, OUI0083), the events
// it raises (OUI0082), its slots (OUI0084, a warning) and the type of its ref.
// A proxy is a struct with two comment lines and plain fields, in the
// component's package or in a package of the module it imports:
//
//	// PlayerProxy is the typed view of <x-player>.
//	//
//	//oneui:element x-player
//	//oneui:slot header
//	type PlayerProxy struct {
//		Src         string
//		Volume      *int                   // a pointer is a nullable number
//		Muted       bool
//		Mode        Mode                   // a named string type is an enum
//		ActiveTab   string `oneui:"name=activeTab"`
//		Duration    float64 `oneui:"readonly"`
//		TimeChanged oneui.Signal[string]   // an event with one argument
//		Ended       oneui.Signal[struct{}] // an event with none
//	}
//
// Every exported field is a property, except a [Signal], which is an event; a
// field tagged readonly cannot be set from a template, `name=` gives the name
// a script host knows (the camel-cased Go name by default: MaxItems is
// maxItems), and a struct with no //oneui:slot line allows every slot name. A
// property is a string, a bool, any integer or floating point type, or a
// named string type, whose typed constants are the values a template may
// write. The template then reads
//
//	<x-player ref="{Player}" src="{Source}" volume="{Volume}" muted
//	    on:time-changed="OnTime">
//	  <b slot="header">{Title}</b>
//	</x-player>
//
// with `Player oneui.ProxyRef[PlayerProxy]` on the component. A property is
// sent as a SetProperty change that names the value's type
// ([changeset.ValueKind]: text, boolean, number or null), so a script host
// sets false, 3 or null rather than text; the change set that carries it has
// protocol version 4 ([changeset.VersionTyped]); a set with neither such a
// property nor a window or document listener keeps version 3. An `on:` handler is subscribed to the proxy's [Signal], not to a
// DOM listener, and the handler method takes the event's argument (or
// nothing); an inline statement reads it as e.
//
// The proxy object comes from the host, an [ElementProxyHost] the context's
// sink implements or [WithElementProxies] supplies. The context asks for it
// only after the sink has applied the commit that created the element, so the
// host can map the node to the element it made, and it asks once per element.
// The host returns the same *PlayerProxy for the same node and calls Raise on
// its signals when the element raises the events. A template that needs a
// proxy and finds no host makes [Context.Mount] return a [*MountError] that wraps
// [ErrNoProxyHost]; the component is mounted anyway.
//
// # Errors
//
// Errors are values. Everything that goes wrong at the wrong time wraps
// [ErrInvalidOperation], and a value the caller passed that cannot be accepted
// wraps [ErrInvalidArgument]; test with errors.Is. A problem with no caller to
// return to (a sink refusing a set, an event for a node with no listener) goes
// to the [WithErrorHandler] function and is remembered for [Context.Err].
//
// # Threading
//
// A [Context], its components and the document they write to belong to one
// goroutine. Use [Loop] to give them one and [Loop.Post] to call in from
// others.
package oneui

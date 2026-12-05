// Package browser runs oneui components in a web page. Built for GOOS=js
// GOARCH=wasm it applies change sets ([changeset], protocol 3) to the real DOM,
// reports DOM events back to the component runtime and mounts components as
// custom elements.
//
// # How it works
//
// A [Host] is the [changeset.Sink] of one container element. The runtime
// ([oneui.Context]) hands it each change set; the host encodes the set in the
// compact binary form, copies it into a JavaScript byte array and calls one
// function of the bundled script ([Glue]), which decodes it and makes the DOM
// calls. One crossing between Go and JavaScript per set keeps updates cheap.
// Events travel the other way: the script listens for the event types the
// component asked for ([changeset.AddListener]) and calls the host, which
// delivers them with [oneui.Context.Dispatch].
//
// # Using it
//
// [Mount] puts one component into an element and returns the running context.
// [Define] registers a component as a custom element: every <tag> in the page
// gets its own context and the component is mounted when the element is
// connected and unmounted when it is removed.
//
//	func main() {
//		browser.Define("x-counter", func() oneui.Component { return &Counter{} })
//		select {} // the page drives the program from here on
//	}
//
// The script is embedded as [Glue]. A page may load it with a script tag
// (oneui-browser.js), and a program may install it with [Install]; the Go side
// does so on its own when it is missing, which needs the page to allow
// Function construction. Pages with a content security policy that forbids it
// should load the file.
//
// # Threads
//
// A WebAssembly program is single threaded. Callbacks from the page (events,
// timers, element lifecycle) run one at a time on the goroutine the Go runtime
// assigns, and a [oneui.Context] and its host must only be used from those
// callbacks or from the program's own goroutines while no callback is running,
// as with any [oneui.Context].
//
// # What needs a browser
//
// Everything except [DecodeEvent] and [Glue] needs GOOS=js and GOARCH=wasm; on
// pkg.go.dev, select the js/wasm build to see the whole API.
//
// This package is the only one of the module that imports syscall/js.
package browser

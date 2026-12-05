// Package dom is the reference document of the change-set protocol: an
// in-memory DOM that applies [changeset.ChangeSet]s, validates them, answers
// selector and accessibility queries and drives events the way a browser's
// default actions would. Component tests use it instead of a real backend; it
// is also the model other backends are checked against.
//
// A [Document] is not safe for concurrent use. It implements
// [changeset.Sink] and [changeset.Queries]. Passing it to oneui.New wires it
// to the component context; [Document.SetDispatcher] does it by hand.
//
// To drive a component in a test, either call the Click, Input and Press
// methods (they take a selector and return an error) or find the element once
// with [Document.Query] and call the methods of the [Node]. The oneuitest
// package wraps both in a few calls.
package dom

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

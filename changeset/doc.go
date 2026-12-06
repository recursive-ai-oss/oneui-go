// Package changeset defines the change-set protocol (versions 1 to 4): the
// backend-neutral stream of document mutations that components write and a
// sink (the reference DOM, a native document or the browser) applies, together
// with the events a sink reports back.
//
// A [ChangeSet] is applied atomically and in order. Node ids are allocated by
// the producer, start at 2 and are never reused; [Root] (1) is the container
// the sink owns. A node is created detached before anything mentions it, and
// an [Insert] of a subtree always comes after the creation of every node in it.
//
// Two encodings are provided: JSON (the shape bridges to other languages use,
// see [ChangeSet.MarshalJSON]) and a compact binary form
// ([ChangeSet.AppendBinary], [DecodeBinary]). Both decoders treat their input
// as untrusted: sizes, counts and string lengths are bounded by [Limits] and a
// malformed input is an error wrapping [ErrMalformed], never a panic.
//
// # Versions
//
// A set carries the lowest version that can express its changes. [Version] (3)
// is what every set without a typed property value has, so a sink that speaks
// version 3 keeps working. Version 4 ([VersionTyped]) adds to [SetProperty] the
// [Change.ValueKind] and [Change.Number], and a set with such a change is
// stamped 4; a sink that implements only version 3 refuses it, as it refuses
// any version above its own, and a sink that reads version 4 and ignores the
// two fields sets the text in Value, as before. In the binary encoding a
// version 4 SetProperty ends with one byte for the kind and, for a number, eight
// bytes of its IEEE 754 bits (little endian); a set of version 3 or lower is
// encoded exactly as before. In JSON the two fields are the optional members
// "valueKind" and "number" of the change.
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

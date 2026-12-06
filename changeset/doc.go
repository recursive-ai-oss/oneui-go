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
// A set carries the lowest version that can express its changes
// ([ChangeSet.MinVersion]). [Version] (3) is what every set without a typed
// property value has, so a sink that speaks version 3 keeps working; it is not
// an upper bound, use [MaxVersion] for that. Version 4 ([VersionTyped]) adds to
// [SetProperty] the [Change.ValueKind] and [Change.Number], and a set with such
// a change is stamped 4. A sink that implements only version 3 refuses the
// whole set, as it refuses any version above its own: that is the fail-safe,
// and a typed write only exists when an application uses typed custom element
// properties, which need a host that reads version 4. A sink that reads
// version 4 and ignores the two fields sets the text in Value, as before.
//
// The members of a typed change agree, so two sinks reading one change get one
// value. The kinds and what they carry (the same as the public protocol
// description of the other OneUI implementations):
//
//	None     Value is text (a Value of "null" means null); Number 0
//	Null     Value "null"; Number 0
//	Text     Value is the string; Number 0
//	Boolean  Value "true" or "false"; Number 1 or 0
//	Number   Value is [FormatNumber] of Number; Number is the double
//
// Decoders derive Value from Number for a number and Number from Value for a
// boolean, and return an error wrapping [ErrMalformed] when the wire members
// disagree. In the binary encoding a version 4 SetProperty ends with one byte
// for the kind and, for a number only, eight bytes of its IEEE 754 bits (little
// endian); a boolean's Number is read from its Value. A set of version 3 or
// lower is encoded exactly as before. In JSON the two fields are the optional
// members "valueKind" and "number" of the change. Both encoders leave the typed
// members out of a set below version 4; [ChangeSet.Check] reports that case.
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

// Package cssvalue matches a CSS value against the property's value definition
// (CSS Values 4 section 2). The definitions are generated from the merged
// property indexes of the CSS specifications.
//
// The match is deliberately lenient: whatever it cannot decide, it accepts.
package cssvalue

//go:generate go run gen.go -in css.json -commit 24b62094d6a59346be0ee53777177a0678eefe6f -date 2026-12-22

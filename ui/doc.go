// Package ui is an engine-free retained UI tree: elements, CSS-model styles
// and style sheets, flexbox layout, input routing and focus, tweens, and a
// display list that a host paints.
//
// Nothing here draws, opens a window or reads a font. A host feeds the tree
// input events and a viewport, calls [Tree.Update] once per frame, and paints
// the commands of [Tree.Frame]. Text is measured through a [TextMeasurer];
// [MonospaceMeasurer] is the documented stand-in that tests and headless runs
// use (0.6 × size wide, 1.2 × size tall per line).
//
// The API has two layers. The low level is explicit: [Element] with
// [Element.Append], [Element.Insert] and friends that return errors, [Style]
// declarations, [StyleSheet] rules, [Tree] and its input methods. The happy
// path is built on it: [Box], [Row], [Column], [Label], [Button] and the
// chained setters on [Element] (Width, Padding, Background, ...) assemble a
// screen in a few lines:
//
//	tree := ui.NewTree(ui.MonospaceMeasurer{})
//	tree.SetViewport(640, 360, 1)
//	screen := ui.Column().Padding(ui.Px(16)).Gap(ui.Px(8))
//	_ = screen.Add(ui.Label("Hello"), ui.Button("Count", func() { n++ }))
//	_ = tree.Root().Add(screen)
//	tree.Update()
//	list := tree.Frame()
//
// # Errors in chains
//
// The chained setters on [Element] and [Style] return the receiver so calls
// can be strung together. A setter given a value it rejects (a negative
// width, a malformed length) leaves the property alone and records the first
// problem; [Element.Err] and [Style.Err] return it, like the sticky error of
// bufio.Writer. Check it once after building. The doc comment of each setter
// says what it rejects.
//
// # Parsing names
//
// The Parse functions (ParseLength, ParseEasing, ParseDisplayMode and the
// other enums) turn the names a style sheet or a data file uses into values;
// each accepts the names its type's String method returns, ignoring case.
// They are for tools that read styles from text.
//
// Lengths are CSS pixels ([Px]), percentages of the parent ([Percent]) or
// scale-aware units ([Units]) that follow the viewport scale. All numbers are
// float64.
//
// A tree and everything attached to it belong to one goroutine; none of the
// types here synchronise.
//
// Tweens ([TweenSet]) and easing ([Easing], CSS Easing Functions Level 1 plus
// the common named curves) are independent of the tree. WCAG 2.x contrast
// helpers ([ContrastRatio], [EnsureContrast]) live here too; the themed
// widgets are in the sub-package kit.
package ui

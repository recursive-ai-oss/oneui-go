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
//	tree.Root().Add(ui.Column(
//		ui.Label("Hello"),
//		ui.Button("Count", func() { n++ }),
//	).Padding(ui.Px(16)).Gap(ui.Px(8)))
//	tree.Update()
//	list := tree.Frame()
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

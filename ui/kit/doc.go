// Package kit is the component kit built on the retained tree: buttons,
// toggles, radio groups, sliders, steppers, dropdowns, tabs, dialogs, lists,
// tables, scroll views and text inputs, a light and a dark theme, input
// glyphs and tooltips. Every widget is a [ui.Element] subtree built from
// public tree API, so applications can build their own beside them.
//
// # Shape of the constructors
//
// A constructor takes what the widget cannot do without as positional
// arguments (Button: the text and the click function) and everything else as
// options: Button("Save", save, kit.ID("save"), kit.Kind(kit.ButtonPrimary)).
// The doc of each constructor lists the options it reads; one it does not read
// is ignored. Lists and tables take an option struct (ListOptions,
// TableOptions) because their callbacks are generic.
//
// # Host
//
// A [Host] installs a theme in a tree, routes input to it (Host.Dispatch),
// shows tooltips and owns the clipboard text fields use ([WithClipboard],
// Host.SetTreeClipboard). Nothing in the package is process-global state; two
// trees in one process have separate clipboards.
//
// A tree and everything built on it belong to one goroutine.
package kit

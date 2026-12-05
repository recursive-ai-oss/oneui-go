// Package kit is the component kit built on the retained tree.
package kit

import "recursiveai.org/go/oneui/ui"

// Host installs the kit into a tree.
type Host struct{ tree *ui.Tree }

// Dispatch routes an event through the host.
func (h *Host) Dispatch(e *ui.Event) bool { return h.tree.Dispatch(e) }

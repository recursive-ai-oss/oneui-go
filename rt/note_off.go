//go:build !oneui_reload

package rt

import "recursiveai.org/go/oneui"

// Note records where an element was written in its template. It does nothing
// unless the program is built with the oneui_reload tag.
func Note(*Scope, oneui.NodeID, string, int, int) {}

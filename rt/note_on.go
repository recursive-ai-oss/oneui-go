//go:build oneui_reload

package rt

import "recursiveai.org/go/oneui"

// Note records where an element was written in its template, for tooling and
// template reload.
func Note(s *Scope, n oneui.NodeID, file string, line, col int) {
	s.Ctx.NoteSource(n, oneui.SourceLocation{File: file, Line: line, Col: col})
}

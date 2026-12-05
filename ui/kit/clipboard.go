// Package kit is the component kit built on the retained tree: buttons,
// toggles, radio groups, sliders, steppers, dropdowns, tabs, dialogs, lists,
// tables, scroll views and text inputs, a light and a dark theme, input
// glyphs and tooltips. Every widget is a [ui.Element] subtree built from
// public tree API, so applications can build their own beside them.
package kit

import (
	"sync"

	"recursiveai.org/go/oneui/ui"
)

// Clipboard is where text fields copy to and paste from. The engine host
// supplies the system clipboard; [MemoryClipboard] is the in-process one.
type Clipboard interface {
	// Text returns the clipboard's text; ok is false when it holds none.
	Text() (text string, ok bool)
	// SetText replaces the clipboard's text.
	SetText(text string)
}

// MemoryClipboard is a [Clipboard] held in memory, safe for concurrent use.
type MemoryClipboard struct {
	mu   sync.Mutex
	text string
	set  bool
}

// Text implements [Clipboard]; ok is false until the first SetText.
func (m *MemoryClipboard) Text() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text, m.set
}

// SetText implements [Clipboard].
func (m *MemoryClipboard) SetText(s string) {
	m.mu.Lock()
	m.text, m.set = s, true
	m.mu.Unlock()
}

var (
	defaultMu        sync.Mutex
	defaultClipboard Clipboard = &MemoryClipboard{}
	treeClipboards             = map[*ui.Tree]Clipboard{}
)

// DefaultClipboard returns the clipboard fields use when neither the field
// nor its tree names one. It starts as a [MemoryClipboard].
func DefaultClipboard() Clipboard {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return defaultClipboard
}

// SetDefaultClipboard replaces the process-wide default clipboard.
func SetDefaultClipboard(c Clipboard) {
	defaultMu.Lock()
	defaultClipboard = c
	defaultMu.Unlock()
}

// SetTreeClipboard makes c the clipboard of every field in the tree that
// names none of its own; a later call replaces the earlier one. A nil c
// removes the tree's clipboard. The association lasts as long as the process
// keeps the tree, so hosts call it once when they create the tree.
func SetTreeClipboard(t *ui.Tree, c Clipboard) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if c == nil {
		delete(treeClipboards, t)
		return
	}
	treeClipboards[t] = c
}

// clipboardFor resolves a field's clipboard: its own, else its tree's, else the default.
func clipboardFor(own Clipboard, t *ui.Tree) Clipboard {
	if own != nil {
		return own
	}
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if c, ok := treeClipboards[t]; ok {
		return c
	}
	return defaultClipboard
}

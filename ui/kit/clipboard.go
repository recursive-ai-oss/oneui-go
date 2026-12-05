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

// clipboards is what a [Host] stores in its tree for the fields in it.
type clipboards struct {
	def  Clipboard // the host's default
	tree Clipboard // set with Host.SetTreeClipboard; wins over def
}

type clipKey struct{}

// clipboardFor resolves a field's clipboard: its own, else its tree's, else
// the host's default. A tree with no [Host] gives its fields one private
// [MemoryClipboard], so copy and paste still work inside the tree.
func clipboardFor(own Clipboard, t *ui.Tree) Clipboard {
	if own != nil {
		return own
	}
	if t == nil {
		return &MemoryClipboard{}
	}
	cs := clipboardsOf(t)
	if cs.tree != nil {
		return cs.tree
	}
	return cs.def
}

func clipboardsOf(t *ui.Tree) *clipboards {
	cs, _ := t.Value(clipKey{}).(*clipboards)
	if cs == nil {
		cs = &clipboards{def: &MemoryClipboard{}}
		t.SetValue(clipKey{}, cs)
	}
	return cs
}

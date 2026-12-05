package kit

import "recursiveai.org/go/oneui/ui"

// TooltipLayerID is the id of the element tooltips appear in.
const TooltipLayerID = "kit/tooltip"

// Host installs the kit into a tree: it adds the theme's style sheet,
// follows the device the user last used for input glyphs, and shows
// tooltips. Route the tree's input through [Host.Dispatch] and call
// [Host.Advance] once per frame.
type Host struct {
	tree    *ui.Tree
	sheet   *ui.StyleSheet
	glyphs  *InputGlyphs
	layer   *ui.Element
	tips    map[*ui.Element]string
	target  *ui.Element
	elapsed float64
	shown   bool
	delay   float64
	x, y    float64
}

// HostOption configures [NewHost].
type HostOption func(*Host)

// WithClipboard sets the clipboard that text fields in the host's tree use when
// they name none of their own. The default is a [MemoryClipboard] private to
// the host; an application passes the system clipboard here.
func WithClipboard(c Clipboard) HostOption {
	return func(h *Host) {
		if c != nil {
			clipboardsOf(h.tree).def = c
		}
	}
}

// SetTreeClipboard makes c the clipboard of every field in the host's tree
// that names none of its own, ahead of the one given to [WithClipboard]. A nil
// c removes it.
func (h *Host) SetTreeClipboard(c Clipboard) { clipboardsOf(h.tree).tree = c }

// SetClipboard replaces the clipboard given to [WithClipboard]. A nil c
// restores a private [MemoryClipboard].
func (h *Host) SetClipboard(c Clipboard) {
	if c == nil {
		c = &MemoryClipboard{}
	}
	clipboardsOf(h.tree).def = c
}

// Clipboard returns the clipboard fields without their own use: the one set
// with [Host.SetTreeClipboard], else the host's.
func (h *Host) Clipboard() Clipboard { return clipboardFor(nil, h.tree) }

// NewHost adds the theme to the tree and returns the host. Call
// [Host.AttachTo] to give it a place for tooltips.
func NewHost(t *ui.Tree, theme *ui.StyleSheet, opts ...HostOption) *Host {
	h := &Host{tree: t, sheet: theme, glyphs: newGlyphs(), tips: map[*ui.Element]string{}, delay: 0.5}
	t.AddStyleSheet(theme)
	h.layer = ui.NewElement("TooltipLayer").Named(TooltipLayerID).SetVisible(false)
	h.layer.Style(func(s *ui.Style) {
		s.Position(ui.PositionFixed).Padding(ui.Px(6), ui.Px(10)).PointerEvents(ui.PointerNone)
		s.Var("background-color", "--kit-accent", ui.StyleValue{})
		s.Var("color", "--kit-accent-text", ui.StyleValue{})
		s.Radius(ui.Px(4))
	})
	h.layer.BindStyle(func(s *ui.Style) { s.Left(ui.Px(h.x)).Top(ui.Px(h.y)) })
	for _, o := range opts {
		o(h)
	}
	return h
}

// AttachTo adds the host's tooltip layer to a screen element.
func (h *Host) AttachTo(screen *ui.Element) { _ = screen.Add(h.layer) }

// Tree returns the tree the host serves.
func (h *Host) Tree() *ui.Tree { return h.tree }

// Glyphs returns the input glyph registry.
func (h *Host) Glyphs() *InputGlyphs { return h.glyphs }

// TooltipLayer returns the element tooltips appear in.
func (h *Host) TooltipLayer() *ui.Element { return h.layer }

// TooltipDelay returns how long the pointer must rest on, or keyboard focus
// stay at, an element before its tooltip shows, in seconds (0.5 by default).
func (h *Host) TooltipDelay() float64 { return h.delay }

// SetTooltipDelay sets the tooltip delay in seconds; negative values mean zero.
func (h *Host) SetTooltipDelay(s float64) { h.delay = max(s, 0) }

// SetTheme swaps the style sheet in place; elements keep their state.
func (h *Host) SetTheme(theme *ui.StyleSheet) {
	h.tree.ReplaceStyleSheet(h.sheet, theme)
	h.sheet = theme
}

// Tooltip gives the element a tooltip text; an empty text removes it.
func (h *Host) Tooltip(e *ui.Element, text string) {
	if text == "" {
		delete(h.tips, e)
		return
	}
	h.tips[e] = text
}

// Dispatch routes an event through the tree, tracking the last-used device
// and the tooltip target, then updates the tree. It reports whether the
// event was handled.
func (h *Host) Dispatch(e *ui.Event) bool {
	h.glyphs.Observe(e)
	r := h.tree.Dispatch(e)
	h.track()
	h.tree.Update()
	return r
}

// Advance moves time forward by seconds: tooltips show once their delay has
// passed. It then updates the tree.
func (h *Host) Advance(seconds float64) {
	h.track()
	if h.target != nil && !h.shown {
		h.elapsed += seconds
		if h.elapsed >= h.delay {
			h.show()
		}
	}
	h.tree.Update()
}

func (h *Host) tipFor(e *ui.Element) *ui.Element {
	for ; e != nil; e = e.Parent() {
		if _, ok := h.tips[e]; ok {
			return e
		}
	}
	return nil
}

// track notices a change of tooltip target (hover first, then focus).
func (h *Host) track() {
	t := h.tipFor(h.tree.Hovered())
	if t == nil {
		t = h.tipFor(h.tree.Focused())
	}
	if t == h.target {
		return
	}
	h.target, h.elapsed = t, 0
	h.hide()
}

func (h *Host) hide() {
	h.shown = false
	h.layer.SetVisible(false)
	h.layer.Clear()
}

func (h *Host) show() {
	h.shown = true
	h.layer.Clear()
	_ = h.layer.Add(ui.Label(h.tips[h.target]))
	r := h.target.AbsoluteBounds()
	h.x, h.y = r.X, r.Bottom()+4
	h.layer.SetVisible(true)
}

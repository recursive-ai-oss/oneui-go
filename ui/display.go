package ui

import (
	"fmt"
	"strings"
)

// DrawKind is the kind of a [DrawCommand].
type DrawKind uint8

// Draw command kinds.
const (
	DrawRect DrawKind = iota
	DrawBorder
	DrawShadow
	DrawImage
	DrawText
	DrawPushClip
	DrawPopClip
	DrawPushTransform
	DrawPopTransform
	DrawPushOpacity
	DrawPopOpacity
	DrawBackdropBlur
)

var drawKindNames = []string{"Rect", "Border", "Shadow", "Image", "Text", "PushClip", "PopClip", "PushTransform", "PopTransform", "PushOpacity", "PopOpacity", "BackdropBlur"}

// String returns the kind's name, such as "PushClip".
func (k DrawKind) String() string { return enumString(drawKindNames, int(k), "DrawKind") }

// DrawCommand is one step of a frame. Which fields apply depends on Kind:
// Color for Rect, Border, Shadow, Text and Image (the tint);
// Value for PushOpacity, BackdropBlur (radius) and Shadow (blur); Widths
// for Border (an outline is a Border around the box); Radii for Rect; Transform for PushTransform as a
// row-vector matrix [m11 m12 m21 m22 m31 m32]; TextRun (an index into
// [DisplayList.TextRuns]) for Text; Resource and Pixelated for Image.
// Source is the element that produced the command.
type DrawCommand struct {
	Kind      DrawKind
	Bounds    Rect
	Color     Color
	Value     float64
	Widths    Edges
	Radii     CornerRadii
	Transform [6]float64
	TextRun   int
	Resource  string
	Pixelated bool
	Source    *Element
}

// TextRun is the text a Text command draws, with its resolved style and the
// line breaks the measurer chose for the box.
type TextRun struct {
	Text      string
	Style     TextStyle
	Lines     []TextLine
	LineCount int
}

// DisplayList is a frame as a flat list of commands in paint order, ready
// for any renderer.
type DisplayList struct {
	Width, Height, Scale float64
	Commands             []DrawCommand
	TextRuns             []TextRun
}

// Frame updates the tree and returns its display list.
func (t *Tree) Frame() *DisplayList {
	t.Update()
	dl := &DisplayList{Width: t.width, Height: t.height, Scale: t.scale,
		Commands: make([]DrawCommand, 0, t.commands), TextRuns: make([]TextRun, 0, t.textRuns)}
	lines := make([]TextLine, 0, t.textLines) // one array for the lines of every run
	t.paint(dl, t.root, &lines)
	t.commands, t.textRuns, t.textLines = len(dl.Commands), len(dl.TextRuns), len(lines)
	return dl
}

func (t *Tree) paint(dl *DisplayList, e *Element, lines *[]TextLine) {
	if !e.inFlow() {
		return
	}
	cs := e.computed
	b := e.abs
	push := func(c DrawCommand) {
		c.Source = e
		dl.Commands = append(dl.Commands, c)
	}
	m, identity := t.transformOf(e)
	if !identity {
		push(DrawCommand{Kind: DrawPushTransform, Bounds: b, Transform: m})
	}
	op := cs.float(pOpacity)
	if op < 1 {
		push(DrawCommand{Kind: DrawPushOpacity, Bounds: b, Value: op})
	}
	visible := VisibilityMode(cs.enum(pVisibility)) == VisibilityVisible
	if visible {
		t.paintSelf(dl, e, lines, push)
	}
	clips := OverflowMode(cs.enum(pOverflowX)).clips() || OverflowMode(cs.enum(pOverflowY)).clips()
	if clips {
		push(DrawCommand{Kind: DrawPushClip, Bounds: b})
	}
	for _, c := range sortedByZ(e.children) {
		t.paint(dl, c, lines)
	}
	if clips {
		push(DrawCommand{Kind: DrawPopClip, Bounds: b})
	}
	if visible {
		if w, _ := t.resolve(cs.length(pOutlineW), 0); w > 0 {
			off, _ := t.resolve(cs.length(pOutlineOffset), 0)
			g := off + w
			push(DrawCommand{Kind: DrawBorder, Bounds: Rect{b.X - g, b.Y - g, b.W + 2*g, b.H + 2*g}, Color: cs.color(pOutlineColor), Widths: Edges{w, w, w, w}})
		}
	}
	if op < 1 {
		push(DrawCommand{Kind: DrawPopOpacity, Bounds: b})
	}
	if !identity {
		push(DrawCommand{Kind: DrawPopTransform, Bounds: b})
	}
}

func (t *Tree) paintSelf(dl *DisplayList, e *Element, lines *[]TextLine, push func(DrawCommand)) {
	cs := e.computed
	b := e.abs
	if sc := cs.color(pShadowColor); sc.A > 0 {
		sx, _ := t.resolve(cs.length(pShadowX), 0)
		sy, _ := t.resolve(cs.length(pShadowY), 0)
		bl, _ := t.resolve(cs.length(pShadowBlur), 0)
		sp, _ := t.resolve(cs.length(pShadowSpread), 0)
		push(DrawCommand{Kind: DrawShadow, Bounds: Rect{b.X + sx - sp, b.Y + sy - sp, b.W + 2*sp, b.H + 2*sp}, Color: sc, Value: bl})
	}
	if bl, _ := t.resolve(cs.length(pBackdropBlur), 0); bl > 0 {
		push(DrawCommand{Kind: DrawBackdropBlur, Bounds: b, Value: bl})
	}
	if bg := cs.color(pBgColor); bg.A > 0 {
		var r CornerRadii
		r.TopLeft, _ = t.resolve(cs.length(pRadiusTL), b.W)
		r.TopRight, _ = t.resolve(cs.length(pRadiusTR), b.W)
		r.BottomRight, _ = t.resolve(cs.length(pRadiusBR), b.W)
		r.BottomLeft, _ = t.resolve(cs.length(pRadiusBL), b.W)
		push(DrawCommand{Kind: DrawRect, Bounds: b, Color: bg, Radii: r})
	}
	in := e.lx0
	if in.b != [4]float64{} {
		push(DrawCommand{Kind: DrawBorder, Bounds: b, Color: cs.color(pBorderColor), Widths: Edges{Left: in.b[3], Top: in.b[0], Right: in.b[1], Bottom: in.b[2]}})
	}
	if id := cs.v[pBgImage].txt; id != "" {
		push(DrawCommand{Kind: DrawImage, Bounds: b, Color: cs.color(pBgTint), Resource: id, Pixelated: ImageRendering(cs.enum(pImageRendering)) == RenderPixelated})
	}
	switch e.kind {
	case "Image", "PixelImage":
		push(DrawCommand{Kind: DrawImage, Bounds: b, Color: cs.color(pBgTint), Resource: e.asset, Pixelated: e.pixelated || ImageRendering(cs.enum(pImageRendering)) == RenderPixelated})
	case "Label":
		if e.text != "" {
			st := t.textStyle(e)
			cb := Rect{b.X + in.b[3] + in.p[3], b.Y + in.b[0] + in.p[0], max(0, b.W-in.pb(true)), max(0, b.H-in.pb(false))}
			from := len(*lines)
			*lines = append(*lines, e.textLines...)
			var own []TextLine // nil for no lines, and capped so an append cannot reach the next run
			if n := len(*lines); n > from {
				own = (*lines)[from:n:n]
			}
			dl.TextRuns = append(dl.TextRuns, TextRun{Text: e.text, Style: st, Lines: own, LineCount: len(e.textLines)})
			push(DrawCommand{Kind: DrawText, Bounds: cb, Color: cs.color(pColor), TextRun: len(dl.TextRuns) - 1})
		}
	}
}

// ToText renders the list one command per line, deterministically, for
// comparing frames.
func (dl *DisplayList) ToText() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "frame %gx%g@%g\n", dl.Width, dl.Height, dl.Scale)
	for _, c := range dl.Commands {
		fmt.Fprintf(&sb, "%s %g,%g,%g,%g", c.Kind, c.Bounds.X, c.Bounds.Y, c.Bounds.W, c.Bounds.H)
		switch c.Kind {
		case DrawRect, DrawBorder, DrawShadow, DrawText, DrawImage:
			fmt.Fprintf(&sb, " %s", c.Color)
		}
		if c.Kind == DrawText {
			fmt.Fprintf(&sb, " %q", dl.TextRuns[c.TextRun].Text)
		}
		if c.Kind == DrawPushTransform {
			fmt.Fprintf(&sb, " %v", c.Transform)
		}
		if c.Kind == DrawPushOpacity || c.Kind == DrawBackdropBlur {
			fmt.Fprintf(&sb, " %g", c.Value)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

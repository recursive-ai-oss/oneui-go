package ui

import (
	"cmp"
	"math"
	"slices"
)

// Layout implements the flex subset the retained tree supports: one
// container per element with flex-direction, wrap, grow, shrink, basis,
// order, gaps, justify-content, align-items/self/content, margins, padding,
// borders, box-sizing, min/max sizes, percentages, and relative, absolute
// and fixed positioning. There is no min-content sizing: an item shrinks
// below its content when flex-shrink says so (CSS Flexbox Level 1 sections
// 9.2 to 9.7, without the automatic minimum size).

const indefinite = -1.0

type layoutCache struct {
	pass    uint64
	entries []cacheEntry
}

type cacheEntry struct{ cw, ch, w, h float64 }

type boxInsets struct{ m, p, b [4]float64 } // top, right, bottom, left

func (t *Tree) resolve(l Length, ref float64) (float64, bool) {
	switch l.Unit {
	case UnitPx:
		return l.Value, true
	case UnitUI:
		return l.Value * t.scale, true
	case UnitPercent:
		if ref < 0 {
			return 0, false
		}
		return l.Value / 100 * ref, true
	}
	return 0, false
}

func (t *Tree) insetsOf(e *Element, ref float64) boxInsets {
	if ref < 0 {
		ref = 0
	}
	c := e.computed
	var in boxInsets
	for i, p := range []propID{pMarginT, pMarginR, pMarginB, pMarginL} {
		in.m[i], _ = t.resolve(c.length(p), ref)
	}
	for i, p := range []propID{pPaddingT, pPaddingR, pPaddingB, pPaddingL} {
		in.p[i], _ = t.resolve(c.length(p), ref)
	}
	for i, p := range []propID{pBorderT, pBorderR, pBorderB, pBorderL} {
		in.b[i], _ = t.resolve(c.length(p), 0)
	}
	return in
}

func (in boxInsets) pb(horizontal bool) float64 {
	if horizontal {
		return in.p[1] + in.p[3] + in.b[1] + in.b[3]
	}
	return in.p[0] + in.p[2] + in.b[0] + in.b[2]
}

func (in boxInsets) margin(horizontal bool) float64 {
	if horizontal {
		return in.m[1] + in.m[3]
	}
	return in.m[0] + in.m[2]
}

// borderBoxSize converts a style length into a border-box size.
func (t *Tree) borderBox(e *Element, l Length, ref float64, pb float64) (float64, bool) {
	v, ok := t.resolve(l, ref)
	if !ok {
		return 0, false
	}
	if BoxSizing(e.computed.enum(pBoxSizing)) == BoxSizingContent {
		return v + pb, true
	}
	return math.Max(v, pb), true
}

func (t *Tree) clampBox(e *Element, v float64, horizontal bool, ref, pb float64) float64 {
	minP, maxP := pMinH, pMaxH
	if horizontal {
		minP, maxP = pMinW, pMaxW
	}
	if mx, ok := t.borderBox(e, e.computed.length(maxP), ref, pb); ok && v > mx {
		v = mx
	}
	if mn, ok := t.borderBox(e, e.computed.length(minP), ref, pb); ok && v < mn {
		v = mn
	}
	return v
}

func (e *Element) inFlow() bool {
	return !e.hidden && DisplayMode(e.computed.enum(pDisplay)) != DisplayNone
}

func (e *Element) positioned() PositionMode { return PositionMode(e.computed.enum(pPosition)) }

// contentSize returns the content-box size of an element's own content for
// the given constraints (indefinite = -1): text, an image, or the flow of
// its children.
func (t *Tree) contentSize(e *Element, cw, ch float64) (float64, float64) {
	switch {
	case e.kind == "Label":
		st := &t.measuring
		*st = t.textStyle(e)
		maxw := math.Inf(1)
		if cw >= 0 {
			maxw = cw
		}
		sz := t.measurer.Measure(e.text, st, maxw)
		return sz.Width, sz.Height
	case e.kind == "Image" || e.kind == "PixelImage":
		return e.imgW, e.imgH
	}
	if len(e.children) == 0 {
		return 0, 0
	}
	if e.lx.pass != t.pass {
		e.lx.pass = t.pass
		e.lx.entries = e.lx.entries[:0]
	}
	for _, c := range e.lx.entries {
		if c.cw == cw && c.ch == ch {
			return c.w, c.h
		}
	}
	w, h := t.flexLayout(e, cw, ch, false)
	e.lx.entries = append(e.lx.entries, cacheEntry{cw, ch, w, h})
	return w, h
}

type fitem struct {
	e             *Element
	in            boxInsets
	base, hyp     float64
	main, cross   float64 // final border-box sizes
	crossStyle    float64 // definite cross border-box size from style, or -1
	frozen        bool
	grow, shrink  float64
	pos, crossPos float64
	crossAuto     bool
	outerCross    float64
}

type fline struct {
	items    []*fitem
	mainUsed float64
	cross    float64
	crossPos float64
}

// flexScratch is the working memory of one flexLayout call. A layout nests, so the tree keeps a
// free list of them.
type flexScratch struct {
	slab     []fitem
	items    []*fitem
	lineSlab []fline
	lines    []*fline
	viol     []float64
}

func (t *Tree) takeFlex() *flexScratch {
	if n := len(t.flexFree); n > 0 {
		s := t.flexFree[n-1]
		t.flexFree = t.flexFree[:n-1]
		return s
	}
	return &flexScratch{}
}

// putFlex returns s, letting go of the elements it points at.
func (t *Tree) putFlex(s *flexScratch) {
	clear(s.slab)
	t.flexFree = append(t.flexFree, s)
}

// flexLayout lays out the children of e inside a content box of cw by ch
// (indefinite for an axis whose size follows the content) and returns the
// content-box size used. With apply it also stores each child's bounds and
// lays the children out in turn.
func (t *Tree) flexLayout(e *Element, cw, ch float64, apply bool) (float64, float64) {
	cs := e.computed
	dir := FlexDirection(cs.enum(pDirection))
	row := dir == DirectionRow || dir == DirectionRowReverse
	rev := dir == DirectionRowReverse || dir == DirectionColumnReverse
	wrap := FlexWrap(cs.enum(pWrap))
	mainSize, crossSize := cw, ch
	gapMain, _ := t.resolve(cs.length(pColGap), mainSize)
	gapCross, _ := t.resolve(cs.length(pRowGap), crossSize)
	if !row {
		mainSize, crossSize = ch, cw
		gapMain, _ = t.resolve(cs.length(pRowGap), mainSize)
		gapCross, _ = t.resolve(cs.length(pColGap), crossSize)
	}
	ref := cw // percentages of margins and padding resolve against the width

	scratch := t.takeFlex()
	defer t.putFlex(scratch)
	// Sized up front: items and lines are pointed at, so the slabs must not move.
	if n := len(e.children); cap(scratch.slab) < n {
		scratch.slab, scratch.lineSlab = make([]fitem, 0, n), make([]fline, 0, n+1)
	} else if cap(scratch.lineSlab) == 0 {
		scratch.lineSlab = make([]fline, 0, 1)
	}
	slab, items := scratch.slab[:0], scratch.items[:0]
	for _, c := range e.children {
		if !c.inFlow() || c.positioned() != PositionRelative {
			continue
		}
		slab = append(slab, fitem{e: c})
		items = append(items, &slab[len(slab)-1])
	}
	scratch.slab, scratch.items = slab, items
	slices.SortStableFunc(items, func(a, b *fitem) int {
		return cmp.Compare(a.e.computed.float(pOrder), b.e.computed.float(pOrder))
	})
	alignItems := Align(cs.enum(pAlignItems))
	alignOf := func(it *fitem) Align {
		if a := Align(it.e.computed.enum(pAlignSelf)); a != AlignAuto {
			return a
		}
		if alignItems == AlignAuto {
			return AlignStretch
		}
		return alignItems
	}

	crossRefSize := crossSize
	for _, it := range items {
		c := it.e
		it.in = t.insetsOf(c, ref)
		pbM, pbC := it.in.pb(row), it.in.pb(!row)
		mM, mC := it.in.margin(row), it.in.margin(!row)
		wP, hP := pWidth, pHeight
		mainP, crossP := wP, hP
		if !row {
			mainP, crossP = hP, wP
		}
		// cross size from style, or from stretch when the container's cross size is known
		it.crossStyle = indefinite
		if v, ok := t.borderBox(c, cs0(c, crossP), crossRefSize, pbC); ok {
			it.crossStyle = v
		}
		it.crossAuto = it.crossStyle < 0
		crossInner := indefinite
		if it.crossStyle >= 0 {
			crossInner = math.Max(0, it.crossStyle-pbC)
		} else if alignOf(it) == AlignStretch && crossSize >= 0 && wrap == WrapNone {
			crossInner = math.Max(0, crossSize-mC-pbC)
		}
		// base size
		basisL := c.computed.length(pBasis)
		var base float64
		if v, ok := t.borderBox(c, basisL, mainSize, pbM); ok {
			base = v
		} else if v, ok := t.borderBox(c, cs0(c, mainP), mainSize, pbM); ok {
			base = v
		} else {
			if row {
				mw, _ := t.contentSize(c, indefinite, crossInner)
				base = mw + pbM
			} else {
				_, mh := t.contentSize(c, crossInner, indefinite)
				base = mh + pbM
			}
		}
		it.base = base
		it.grow = c.computed.float(pGrow)
		it.shrink = c.computed.float(pShrink)
		it.hyp = t.clampBox(c, base, row, mainSize, pbM)
		_ = mM
	}

	// split into lines
	// A line is a run of consecutive items: items[from:i].
	lineSlab := append(scratch.lineSlab[:0], fline{})
	cur := &lineSlab[0]
	lines := append(scratch.lines[:0], cur)
	from := 0
	for i, it := range items {
		outer := it.hyp + it.in.margin(row)
		if wrap != WrapNone && mainSize >= 0 && len(cur.items) > 0 && cur.mainUsed+gapMain+outer > mainSize+1e-9 {
			lineSlab = append(lineSlab, fline{})
			cur = &lineSlab[len(lineSlab)-1]
			lines = append(lines, cur)
			from = i
		}
		if len(cur.items) > 0 {
			cur.mainUsed += gapMain
		}
		cur.items = items[from : i+1]
		cur.mainUsed += outer
	}
	scratch.lines = lines

	// resolve flexible lengths per line (CSS Flexbox 9.7)
	for _, ln := range lines {
		for _, it := range ln.items {
			it.main = it.hyp
		}
		if mainSize < 0 {
			continue
		}
		gaps := gapMain * float64(max(len(ln.items)-1, 0))
		var sumHyp float64
		for _, it := range ln.items {
			sumHyp += it.hyp + it.in.margin(row)
		}
		growing := mainSize-gaps-sumHyp > 0
		for _, it := range ln.items {
			f := it.shrink
			if growing {
				f = it.grow
			}
			it.frozen = f == 0 || (growing && it.base > it.hyp) || (!growing && it.base < it.hyp)
			if it.frozen {
				it.main = it.hyp
			} else {
				it.main = it.base
			}
		}
		outerSum := func() float64 {
			u := gaps
			for _, it := range ln.items {
				u += it.main + it.in.margin(row)
			}
			return u
		}
		free0 := mainSize - outerSum()
		for {
			var factor float64
			unfrozen := 0
			for _, it := range ln.items {
				if it.frozen {
					continue
				}
				unfrozen++
				if growing {
					factor += it.grow
				} else {
					factor += it.shrink * it.base
				}
			}
			if unfrozen == 0 {
				break
			}
			rem := mainSize - outerSum()
			if growing && factor < 1 && math.Abs(free0*factor) < math.Abs(rem) {
				rem = free0 * factor
			}
			var total float64
			scratch.viol = slices.Grow(scratch.viol[:0], len(ln.items))
			viol := scratch.viol[:len(ln.items)]
			clear(viol)
			for i, it := range ln.items {
				if it.frozen {
					continue
				}
				tgt := it.base
				if factor > 0 {
					if growing {
						tgt += rem * it.grow / factor
					} else {
						tgt += rem * it.shrink * it.base / factor
					}
				}
				pbM := it.in.pb(row)
				cl := t.clampBox(it.e, math.Max(tgt, pbM), row, mainSize, pbM)
				viol[i] = cl - tgt
				total += viol[i]
				it.main = cl
			}
			for i, it := range ln.items {
				if it.frozen {
					continue
				}
				if total == 0 || (total > 0 && viol[i] > 0) || (total < 0 && viol[i] < 0) {
					it.frozen = true
				}
			}
		}
		ln.mainUsed = outerSum()
	}

	// cross sizes of items and lines
	for _, ln := range lines {
		for _, it := range ln.items {
			pbC := it.in.pb(!row)
			var cr float64
			if it.crossStyle >= 0 {
				cr = it.crossStyle
			} else {
				innerMain := math.Max(0, it.main-it.in.pb(row))
				var cw2, ch2 float64
				if row {
					cw2, ch2 = innerMain, indefinite
				} else {
					cw2, ch2 = indefinite, innerMain
				}
				w, h := t.contentSize(it.e, cw2, ch2)
				if row {
					cr = h + pbC
				} else {
					cr = w + pbC
				}
			}
			it.cross = t.clampBox(it.e, cr, !row, crossRefSize, pbC)
			it.outerCross = it.cross + it.in.margin(!row)
			ln.cross = math.Max(ln.cross, it.outerCross)
		}
	}
	if len(lines) == 1 && crossSize >= 0 {
		lines[0].cross = crossSize
	}
	totalCross := gapCross * float64(len(lines)-1)
	for _, ln := range lines {
		totalCross += ln.cross
	}
	usedCross := crossSize
	if usedCross < 0 {
		usedCross = totalCross
	}
	if len(lines) > 1 || wrap != WrapNone {
		free := usedCross - totalCross
		ac := Align(cs.enum(pAlignContent))
		if ac == AlignAuto {
			ac = AlignStretch
		}
		off, step := 0.0, 0.0
		n := float64(len(lines))
		switch ac {
		case AlignStretch:
			if free > 0 {
				for _, ln := range lines {
					ln.cross += free / n
				}
			}
		case AlignEnd:
			off = free
		case AlignCenter:
			off = free / 2
		case AlignSpaceBetween:
			if len(lines) > 1 && free > 0 {
				step = free / (n - 1)
			}
		case AlignSpaceAround:
			if free > 0 {
				step = free / n
				off = step / 2
			}
		case AlignSpaceEvenly:
			if free > 0 {
				step = free / (n + 1)
				off = step
			}
		}
		pos := off
		for _, ln := range lines {
			ln.crossPos = pos
			pos += ln.cross + gapCross + step
		}
	}
	// stretch and cross alignment
	for _, ln := range lines {
		for _, it := range ln.items {
			a := alignOf(it)
			if a == AlignStretch && it.crossAuto {
				it.cross = t.clampBox(it.e, ln.cross-it.in.margin(!row), !row, crossRefSize, it.in.pb(!row))
				it.cross = math.Max(it.cross, it.in.pb(!row))
			}
			free := ln.cross - it.cross - it.in.margin(!row)
			switch a {
			case AlignEnd:
				it.crossPos = free
			case AlignCenter:
				it.crossPos = free / 2
			default:
				it.crossPos = 0
			}
			it.crossPos += it.in.m[boolIdx(row, 0, 3)]
		}
	}
	usedMain := mainSize
	if usedMain < 0 {
		usedMain = 0
		for _, ln := range lines {
			usedMain = math.Max(usedMain, ln.mainUsed)
		}
	}
	if !apply {
		if row {
			return usedMain, usedCross
		}
		return usedCross, usedMain
	}

	// main-axis positions
	just := Align(cs.enum(pJustify))
	for _, ln := range lines {
		free := usedMain - ln.mainUsed
		off, step := 0.0, 0.0
		n := float64(len(ln.items))
		if free > 0 && n > 0 {
			switch just {
			case AlignEnd:
				off = free
			case AlignCenter:
				off = free / 2
			case AlignSpaceBetween:
				if n > 1 {
					step = free / (n - 1)
				}
			case AlignSpaceAround:
				step = free / n
				off = step / 2
			case AlignSpaceEvenly:
				step = free / (n + 1)
				off = step
			}
		}
		pos := off
		for _, it := range ln.items {
			pos += it.in.m[boolIdx(row, 3, 0)]
			it.pos = pos
			pos += it.main + it.in.m[boolIdx(row, 1, 2)] + gapMain + step
		}
	}
	crossFlip := wrap == WrapReverse
	for _, ln := range lines {
		for _, it := range ln.items {
			mp := it.pos
			if rev {
				mp = usedMain - it.pos - it.main
			}
			cp := ln.crossPos + it.crossPos
			if crossFlip {
				cp = usedCross - (ln.crossPos + it.crossPos - it.in.m[boolIdx(row, 0, 3)] + it.outerCross) + it.in.m[boolIdx(row, 0, 3)]
			}
			var x, y, w, h float64
			if row {
				x, y, w, h = mp, cp, it.main, it.cross
			} else {
				x, y, w, h = cp, mp, it.cross, it.main
			}
			c := it.e
			c.bounds = Rect{e.contentOriginX() + x, e.contentOriginY() + y, w, h}
			t.layoutBox(c, it.in)
		}
	}
	// out-of-flow children
	for _, c := range e.children {
		if c.inFlow() && c.positioned() != PositionRelative {
			t.layoutAbsolute(e, c, row, cw, ch)
		} else if !c.inFlow() {
			c.bounds = Rect{}
			t.layoutHidden(c)
		}
	}
	if row {
		return usedMain, usedCross
	}
	return usedCross, usedMain
}

func cs0(e *Element, p propID) Length { return e.computed.length(p) }

func boolIdx(b bool, t, f int) int {
	if b {
		return t
	}
	return f
}

// Width and Height name the axes in the layout helpers above.
const (
	Width  = 0
	Height = 1
)

func (e *Element) contentOriginX() float64 {
	return e.lx0.b[3] + e.lx0.p[3]
}

func (e *Element) contentOriginY() float64 {
	return e.lx0.b[0] + e.lx0.p[0]
}

// layoutBox finishes one in-flow child whose border box has been placed:
// it records the insets, lays out its own children and computes scroll extents.
func (t *Tree) layoutBox(c *Element, in boxInsets) {
	c.lx0 = in
	c.layoutContent(t)
}

func (e *Element) layoutContent(t *Tree) {
	in := e.lx0
	w, h := e.bounds.W, e.bounds.H
	cw := math.Max(0, w-in.pb(true))
	ch := math.Max(0, h-in.pb(false))
	e.intrinsicW, e.intrinsicH = 0, 0
	switch e.kind {
	case "Label":
		st := &t.measuring
		*st = t.textStyle(e)
		e.textLines = t.measurer.Layout(e.text, st, cw, e.textLines[:0])
		sz := t.measurer.Measure(e.text, st, math.Inf(1))
		e.intrinsicW, e.intrinsicH = sz.Width, sz.Height
	case "Image", "PixelImage":
		e.intrinsicW, e.intrinsicH = e.imgW, e.imgH
	}
	// children are placed relative to this element's border box, so reset origin
	maxR, maxB := 0.0, 0.0
	t.flexLayout(e, cw, ch, true)
	for _, c := range e.children {
		if !c.inFlow() {
			continue
		}
		maxR = math.Max(maxR, c.bounds.X+c.bounds.W+c.lx0.m[1])
		maxB = math.Max(maxB, c.bounds.Y+c.bounds.H+c.lx0.m[2])
	}
	e.scrollW = math.Max(cw, maxR+in.p[1]-in.b[3])
	e.scrollH = math.Max(ch, maxB+in.p[2]-in.b[0])
	if len(e.children) == 0 {
		e.scrollW, e.scrollH = math.Max(cw, e.intrinsicW), math.Max(ch, e.intrinsicH)
	}
	e.maxScroll = Point{math.Max(0, e.scrollW-cw), math.Max(0, e.scrollH-ch)}
	e.scrollX = clamp(e.scrollX, 0, e.maxScroll.X)
	e.scrollY = clamp(e.scrollY, 0, e.maxScroll.Y)
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// layoutHidden zeroes the bounds of a subtree that takes no space.
func (t *Tree) layoutHidden(e *Element) {
	for _, c := range e.children {
		c.bounds = Rect{}
		t.layoutHidden(c)
	}
}

// layoutAbsolute places an absolutely or fixed positioned child against the
// padding box of its parent (or the viewport) using left/right/top/bottom.
func (t *Tree) layoutAbsolute(p, c *Element, row bool, pcw, pch float64) {
	pin := p.lx0
	fixed := c.positioned() == PositionFixed
	var cbX, cbY, cbW, cbH float64
	if fixed {
		cbX, cbY, cbW, cbH = 0, 0, t.width, t.height
	} else {
		cbX, cbY = pin.b[3], pin.b[0]
		cbW = p.bounds.W - pin.b[1] - pin.b[3]
		cbH = p.bounds.H - pin.b[0] - pin.b[2]
	}
	in := t.insetsOf(c, cbW)
	cs := c.computed
	pbW, pbH := in.pb(true), in.pb(false)
	l, hasL := t.resolve(cs.length(pLeft), cbW)
	r, hasR := t.resolve(cs.length(pRight), cbW)
	tp, hasT := t.resolve(cs.length(pTop), cbH)
	b, hasB := t.resolve(cs.length(pBottom), cbH)
	w, hasW := t.borderBox(c, cs.length(pWidth), cbW, pbW)
	h, hasH := t.borderBox(c, cs.length(pHeight), cbH, pbH)
	if !hasW && hasL && hasR {
		w, hasW = math.Max(pbW, cbW-l-r-in.m[1]-in.m[3]), true
	}
	if !hasH && hasT && hasB {
		h, hasH = math.Max(pbH, cbH-tp-b-in.m[0]-in.m[2]), true
	}
	if !hasW || !hasH {
		cwIn := indefinite
		if hasW {
			cwIn = math.Max(0, w-pbW)
		}
		chIn := indefinite
		if hasH {
			chIn = math.Max(0, h-pbH)
		}
		mw, mh := t.contentSize(c, cwIn, chIn)
		if !hasW {
			w = mw + pbW
		}
		if !hasH {
			h = mh + pbH
		}
	}
	w = t.clampBox(c, w, true, cbW, pbW)
	h = t.clampBox(c, h, false, cbH, pbH)
	var x, y float64
	switch {
	case hasL:
		x = cbX + l + in.m[3]
	case hasR:
		x = cbX + cbW - r - w - in.m[1]
	default:
		x = p.contentOriginX() + in.m[3]
	}
	switch {
	case hasT:
		y = cbY + tp + in.m[0]
	case hasB:
		y = cbY + cbH - b - h - in.m[2]
	default:
		y = p.contentOriginY() + in.m[0]
	}
	c.bounds = Rect{x, y, w, h}
	if fixed {
		c.fixedAt = &Point{x, y}
	} else {
		c.fixedAt = nil
	}
	t.layoutBox(c, in)
}

// updateAbs derives screen rectangles from relative bounds and scroll offsets.
func (t *Tree) updateAbs(e *Element, ox, oy float64) {
	if e.fixedAt != nil {
		e.abs = Rect{e.fixedAt.X, e.fixedAt.Y, e.bounds.W, e.bounds.H}
		e.bounds.X, e.bounds.Y = e.abs.X-ox, e.abs.Y-oy
	} else {
		e.abs = Rect{ox + e.bounds.X, oy + e.bounds.Y, e.bounds.W, e.bounds.H}
	}
	for _, c := range e.children {
		t.updateAbs(c, e.abs.X-e.scrollX, e.abs.Y-e.scrollY)
	}
}

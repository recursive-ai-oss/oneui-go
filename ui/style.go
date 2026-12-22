package ui

import "strings"

type declKind uint8

const (
	declValue     declKind = iota // prop = val
	declVar                       // prop = token(name), else fallback
	declToken                     // --name = val
	declTokenFrom                 // --name = token(other), else fallback
)

type decl struct {
	kind     declKind
	prop     propID
	val      StyleValue
	name     string // token being defined, or token being read
	other    string
	fallback StyleValue
}

// Style is an ordered list of declarations: a rule's body, an element's
// inline style, or a bound style. Later declarations of the same property
// win. The typed methods always succeed; [Style.Set], [Style.Var],
// [Style.Token] and [Style.TokenFrom] take names and so can fail with
// [ErrStyle]: they return the error and also keep the first one for
// [Style.Err].
//
// A Style is a value you fill in a callback: the receiver is only valid
// during the call.
type Style struct {
	decls []decl
	err   error
}

// Err returns the first error recorded by a name-based method.
func (s *Style) Err() error { return s.err }

func (s *Style) fail(err error) error {
	if s.err == nil {
		s.err = err
	}
	return err
}

func (s *Style) put(p propID, v StyleValue) *Style {
	s.decls = append(s.decls, decl{kind: declValue, prop: p, val: v})
	return s
}

func (s *Style) putLen(p propID, l Length) *Style { return s.put(p, ln(l)) }
func (s *Style) putEnum(p propID, i int) *Style   { return s.put(p, enumInit(i)) }

// Set declares the property with the given CSS name, such as "width",
// "background-color" or "flex-grow". An unknown name or a value of the wrong
// type returns [ErrStyle].
func (s *Style) Set(cssName string, v StyleValue) error {
	p, ok := propByName[cssName]
	if !ok {
		return s.fail(styleErr("unknown property %q", cssName))
	}
	cv, err := props[p].coerce(v)
	if err != nil {
		return s.fail(err)
	}
	s.decls = append(s.decls, decl{kind: declValue, prop: p, val: cv})
	return nil
}

func checkToken(name string) error {
	if len(name) < 3 || !strings.HasPrefix(name, "--") {
		return styleErr("token name %q must start with --", name)
	}
	return nil
}

// Token defines a design token, a named value that this element and its
// descendants read with [Style.Var]. The name starts with "--".
func (s *Style) Token(name string, v StyleValue) error {
	if err := checkToken(name); err != nil {
		return s.fail(err)
	}
	if !v.IsSet() {
		return s.fail(styleErr("token %s has no value", name))
	}
	s.decls = append(s.decls, decl{kind: declToken, name: name, val: v})
	return nil
}

// TokenFrom defines the token name as another token's value, or fallback
// when the other is not defined.
func (s *Style) TokenFrom(name, other string, fallback StyleValue) error {
	if err := checkToken(name); err != nil {
		return s.fail(err)
	}
	if err := checkToken(other); err != nil {
		return s.fail(err)
	}
	s.decls = append(s.decls, decl{kind: declTokenFrom, name: name, other: other, fallback: fallback})
	return nil
}

// Var declares a property whose value is the named token as seen from this
// element, or fallback when no ancestor defines it.
func (s *Style) Var(cssName, token string, fallback StyleValue) error {
	p, ok := propByName[cssName]
	if !ok {
		return s.fail(styleErr("unknown property %q", cssName))
	}
	if err := checkToken(token); err != nil {
		return s.fail(err)
	}
	if fallback.IsSet() {
		if _, err := props[p].coerce(fallback); err != nil {
			return s.fail(err)
		}
	}
	s.decls = append(s.decls, decl{kind: declVar, prop: p, name: token, fallback: fallback})
	return nil
}

func (s *Style) four(top, right, bottom, left propID, l []Length) *Style {
	var t, r, b, lf Length
	switch len(l) {
	case 1:
		t, r, b, lf = l[0], l[0], l[0], l[0]
	case 2:
		t, r, b, lf = l[0], l[1], l[0], l[1]
	case 4:
		t, r, b, lf = l[0], l[1], l[2], l[3]
	default:
		s.fail(styleErr("%s takes 1, 2 or 4 lengths, not %d", props[top].name, len(l)))
		return s
	}
	return s.putLen(top, t).putLen(right, r).putLen(bottom, b).putLen(left, lf)
}

// AlignContent distributes wrapped lines along the cross axis.
func (s *Style) AlignContent(v Align) *Style { return s.putEnum(pAlignContent, int(v)) }

// AlignItems sets the default cross-axis alignment of the children.
func (s *Style) AlignItems(v Align) *Style { return s.putEnum(pAlignItems, int(v)) }

// AlignSelf overrides AlignItems for this element.
func (s *Style) AlignSelf(v Align) *Style { return s.putEnum(pAlignSelf, int(v)) }

// Anchor pins the element to a point of its parent (or of the screen when
// toScreen) with an offset: it becomes absolutely positioned (fixed when
// toScreen) with edges, and for the centre and middle-edge anchors a
// translation of half its own size.
func (s *Style) Anchor(point AnchorPoint, x, y Length, toScreen bool) *Style {
	pos := PositionAbsolute
	if toScreen {
		pos = PositionFixed
	}
	s.putEnum(pPosition, int(pos))
	half := Percent(-50)
	switch point {
	case AnchorTopLeft:
		s.putLen(pLeft, x).putLen(pTop, y)
	case AnchorTop:
		s.putLen(pLeft, Percent(50)).putLen(pTop, y).putLen(pTranslateX, half)
	case AnchorTopRight:
		s.putLen(pRight, x).putLen(pTop, y)
	case AnchorLeft:
		s.putLen(pLeft, x).putLen(pTop, Percent(50)).putLen(pTranslateY, half)
	case AnchorCenter:
		s.putLen(pLeft, Percent(50)).putLen(pTop, Percent(50)).putLen(pTranslateX, half).putLen(pTranslateY, half)
	case AnchorRight:
		s.putLen(pRight, x).putLen(pTop, Percent(50)).putLen(pTranslateY, half)
	case AnchorBottomLeft:
		s.putLen(pLeft, x).putLen(pBottom, y)
	case AnchorBottom:
		s.putLen(pLeft, Percent(50)).putLen(pBottom, y).putLen(pTranslateX, half)
	case AnchorBottomRight:
		s.putLen(pRight, x).putLen(pBottom, y)
	case AnchorFill:
		s.Inset(Px(0))
	}
	return s
}

// BackdropBlur blurs what is behind the element by the given radius.
func (s *Style) BackdropBlur(v Length) *Style { return s.putLen(pBackdropBlur, v) }

// Background fills the border box with a colour.
func (s *Style) Background(c Color) *Style { return s.put(pBgColor, col(c)) }

// BackgroundImage paints the art asset with the given id inside the border
// box.
func (s *Style) BackgroundImage(id string) *Style { return s.put(pBgImage, txt(id)) }

// BackgroundPosition offsets the background image.
func (s *Style) BackgroundPosition(x, y Length) *Style {
	return s.putLen(pBgPosX, x).putLen(pBgPosY, y)
}

// BackgroundRepeat tiles the background image.
func (s *Style) BackgroundRepeat(v BackgroundRepeat) *Style { return s.putEnum(pBgRepeat, int(v)) }

// BackgroundSize sets the background image size by keyword.
func (s *Style) BackgroundSize(v BackgroundSizing) *Style { return s.putEnum(pBgSize, int(v)) }

// BackgroundSizeLengths sets the background image size explicitly.
func (s *Style) BackgroundSizeLengths(w, h Length) *Style {
	return s.putEnum(pBgSize, int(BackgroundAuto)).putLen(pBgSizeW, w).putLen(pBgSizeH, h)
}

// BackgroundSlice makes the background image a nine-slice with the given
// inset on every side: corners keep their size, edges stretch.
func (s *Style) BackgroundSlice(v Length) *Style { return s.putLen(pBgSlice, v) }

// BackgroundTint multiplies the background image by a colour.
func (s *Style) BackgroundTint(c Color) *Style { return s.put(pBgTint, col(c)) }

// Basis sets the flex basis.
func (s *Style) Basis(v Length) *Style { return s.putLen(pBasis, v) }

// Border sets all four border widths and the border colour.
func (s *Style) Border(width Length, c Color) *Style {
	return s.BorderWidth(width).BorderColor(c)
}

// BorderColor sets the border colour.
func (s *Style) BorderColor(c Color) *Style { return s.put(pBorderColor, col(c)) }

// BorderWidth sets border widths: one length for all sides, two for
// vertical and horizontal, or four in the order top, right, bottom, left.
func (s *Style) BorderWidth(l ...Length) *Style {
	return s.four(pBorderT, pBorderR, pBorderB, pBorderL, l)
}

// Bottom sets the bottom edge offset of a positioned element.
func (s *Style) Bottom(v Length) *Style { return s.putLen(pBottom, v) }

// BoxSizing selects what width and height measure.
func (s *Style) BoxSizing(v BoxSizing) *Style { return s.putEnum(pBoxSizing, int(v)) }

// ColumnGap sets the gap between columns.
func (s *Style) ColumnGap(v Length) *Style { return s.putLen(pColGap, v) }

// Cursor sets the mouse cursor over the element.
func (s *Style) Cursor(v CursorShape) *Style { return s.putEnum(pCursor, int(v)) }

// Direction sets the main axis of the children.
func (s *Style) Direction(v FlexDirection) *Style { return s.putEnum(pDirection, int(v)) }

// Display shows or removes the element.
func (s *Style) Display(v DisplayMode) *Style { return s.putEnum(pDisplay, int(v)) }

// Flex sets grow, shrink and basis together.
func (s *Style) Flex(grow, shrink float64, basis Length) *Style {
	return s.put(pGrow, num(grow)).put(pShrink, num(shrink)).putLen(pBasis, basis)
}

// FontFamily names the font family; the host maps it to a font.
func (s *Style) FontFamily(v string) *Style { return s.put(pFontFamily, txt(v)) }

// FontSize sets the text size.
func (s *Style) FontSize(v Length) *Style { return s.putLen(pFontSize, v) }

// FontStyle selects normal or italic text.
func (s *Style) FontStyle(v FontStyle) *Style { return s.putEnum(pFontStyle, int(v)) }

// FontWeight sets the weight, 100 to 900.
func (s *Style) FontWeight(v int) *Style { return s.put(pFontWeight, num(float64(v))) }

// Gap sets the row and column gaps together.
func (s *Style) Gap(v Length) *Style { return s.putLen(pRowGap, v).putLen(pColGap, v) }

// Grow sets the flex grow factor.
func (s *Style) Grow(v float64) *Style { return s.put(pGrow, num(v)) }

// Height sets the height.
func (s *Style) Height(v Length) *Style { return s.putLen(pHeight, v) }

// ImageRendering selects smooth or pixelated image scaling.
func (s *Style) ImageRendering(v ImageRendering) *Style { return s.putEnum(pImageRendering, int(v)) }

// Inset sets left, top, right and bottom together.
func (s *Style) Inset(v Length) *Style {
	return s.putLen(pLeft, v).putLen(pTop, v).putLen(pRight, v).putLen(pBottom, v)
}

// JustifyContent distributes the children along the main axis.
func (s *Style) JustifyContent(v Align) *Style { return s.putEnum(pJustify, int(v)) }

// Left sets the left edge offset of a positioned element.
func (s *Style) Left(v Length) *Style { return s.putLen(pLeft, v) }

// LetterSpacing adds space after every character.
func (s *Style) LetterSpacing(v Length) *Style { return s.putLen(pLetterSpacing, v) }

// LineHeight sets the line height; auto is 1.2 times the font size with the
// monospace measurer and the font's own metrics otherwise.
func (s *Style) LineHeight(v Length) *Style { return s.putLen(pLineHeight, v) }

// Margin sets margins: one length for all sides, two for vertical and
// horizontal, or four in the order top, right, bottom, left.
func (s *Style) Margin(l ...Length) *Style { return s.four(pMarginT, pMarginR, pMarginB, pMarginL, l) }

// MarginTop sets the top margin.
func (s *Style) MarginTop(v Length) *Style { return s.putLen(pMarginT, v) }

// MarginRight sets the right margin.
func (s *Style) MarginRight(v Length) *Style { return s.putLen(pMarginR, v) }

// MarginBottom sets the bottom margin.
func (s *Style) MarginBottom(v Length) *Style { return s.putLen(pMarginB, v) }

// MarginLeft sets the left margin.
func (s *Style) MarginLeft(v Length) *Style { return s.putLen(pMarginL, v) }

// MaxHeight caps the height.
func (s *Style) MaxHeight(v Length) *Style { return s.putLen(pMaxH, v) }

// MaxWidth caps the width.
func (s *Style) MaxWidth(v Length) *Style { return s.putLen(pMaxW, v) }

// MinHeight floors the height; it wins over MaxHeight.
func (s *Style) MinHeight(v Length) *Style { return s.putLen(pMinH, v) }

// MinWidth floors the width; it wins over MaxWidth.
func (s *Style) MinWidth(v Length) *Style { return s.putLen(pMinW, v) }

// Opacity fades the element and its subtree, 0 to 1.
func (s *Style) Opacity(v float64) *Style { return s.put(pOpacity, num(v)) }

// Order places the element among its siblings by ascending order, then by
// position.
func (s *Style) Order(v int) *Style { return s.put(pOrder, num(float64(v))) }

// Outline draws a line outside the border box, offset by offset.
func (s *Style) Outline(width Length, c Color, offset Length) *Style {
	return s.putLen(pOutlineW, width).put(pOutlineColor, col(c)).putLen(pOutlineOffset, offset)
}

// Overflow sets how content past the box is treated, on both axes or (two
// values) horizontally then vertically.
func (s *Style) Overflow(m ...OverflowMode) *Style {
	switch len(m) {
	case 1:
		return s.putEnum(pOverflowX, int(m[0])).putEnum(pOverflowY, int(m[0]))
	case 2:
		return s.putEnum(pOverflowX, int(m[0])).putEnum(pOverflowY, int(m[1]))
	}
	s.fail(styleErr("overflow takes 1 or 2 modes, not %d", len(m)))
	return s
}

// Padding sets paddings: one length for all sides, two for vertical and
// horizontal, or four in the order top, right, bottom, left.
func (s *Style) Padding(l ...Length) *Style {
	return s.four(pPaddingT, pPaddingR, pPaddingB, pPaddingL, l)
}

// PointerEvents lets the element take or ignore the pointer.
func (s *Style) PointerEvents(v PointerEvents) *Style { return s.putEnum(pPointerEvents, int(v)) }

// Position selects flow or absolute positioning.
func (s *Style) Position(v PositionMode) *Style { return s.putEnum(pPosition, int(v)) }

// Radius sets corner radii: one length for all, or four in the order top
// left, top right, bottom right, bottom left.
func (s *Style) Radius(l ...Length) *Style {
	switch len(l) {
	case 1:
		return s.putLen(pRadiusTL, l[0]).putLen(pRadiusTR, l[0]).putLen(pRadiusBR, l[0]).putLen(pRadiusBL, l[0])
	case 4:
		return s.putLen(pRadiusTL, l[0]).putLen(pRadiusTR, l[1]).putLen(pRadiusBR, l[2]).putLen(pRadiusBL, l[3])
	}
	s.fail(styleErr("radius takes 1 or 4 lengths, not %d", len(l)))
	return s
}

// Right sets the right edge offset of a positioned element.
func (s *Style) Right(v Length) *Style { return s.putLen(pRight, v) }

// Rotate turns the element about its centre by degrees, clockwise.
func (s *Style) Rotate(degrees float64) *Style { return s.put(pRotate, num(degrees)) }

// RowGap sets the gap between rows.
func (s *Style) RowGap(v Length) *Style { return s.putLen(pRowGap, v) }

// Scale scales the element about its centre.
func (s *Style) Scale(v float64) *Style { return s.put(pScale, num(v)) }

// Shadow draws a box shadow below the background.
func (s *Style) Shadow(x, y, blur, spread Length, c Color) *Style {
	return s.putLen(pShadowX, x).putLen(pShadowY, y).putLen(pShadowBlur, blur).putLen(pShadowSpread, spread).put(pShadowColor, col(c))
}

// Shrink sets the flex shrink factor.
func (s *Style) Shrink(v float64) *Style { return s.put(pShrink, num(v)) }

// Size sets width and height.
func (s *Style) Size(w, h Length) *Style { return s.putLen(pWidth, w).putLen(pHeight, h) }

// TextAlign aligns lines of text within the element.
func (s *Style) TextAlign(v TextAlignment) *Style { return s.putEnum(pTextAlign, int(v)) }

// TextColor sets the text colour, inherited by descendants.
func (s *Style) TextColor(c Color) *Style { return s.put(pColor, col(c)) }

// Top sets the top edge offset of a positioned element.
func (s *Style) Top(v Length) *Style { return s.putLen(pTop, v) }

// Transition records a CSS-style transition list such as "opacity 150ms".
// The tree keeps the text; a host that animates reads it.
func (s *Style) Transition(v string) *Style { return s.put(pTransition, txt(v)) }

// Translate moves the element visually; percentages are of its own size.
func (s *Style) Translate(x, y Length) *Style { return s.putLen(pTranslateX, x).putLen(pTranslateY, y) }

// Visibility hides the element's own painting and pointer input while it
// keeps its space; descendants may set Visible again.
func (s *Style) Visibility(v VisibilityMode) *Style { return s.putEnum(pVisibility, int(v)) }

// WhiteSpace selects text wrapping.
func (s *Style) WhiteSpace(v WhiteSpace) *Style { return s.putEnum(pWhiteSpace, int(v)) }

// Width sets the width.
func (s *Style) Width(v Length) *Style { return s.putLen(pWidth, v) }

// Wrap selects whether flex lines wrap.
func (s *Style) Wrap(v FlexWrap) *Style { return s.putEnum(pWrap, int(v)) }

// ZIndex orders painting and hit testing among siblings.
func (s *Style) ZIndex(v int) *Style { return s.put(pZIndex, num(float64(v))) }

// ComputedStyle is the resolved value of every property of one element as
// of the last [Tree.Update]: cascade, inheritance and tokens applied.
type ComputedStyle struct {
	v      [numProps]StyleValue
	tokens map[string]StyleValue
}

// Get returns the property's value as CSS text, "" for an unknown name.
// Lengths keep their unit ("10px", "50%", "auto"), enums are CSS keywords,
// colours are hex.
func (c *ComputedStyle) Get(cssName string) string {
	p, ok := propByName[cssName]
	if !ok {
		return ""
	}
	return props[p].format(c.v[p])
}

// Token returns a design token visible at this element.
func (c *ComputedStyle) Token(name string) (StyleValue, bool) {
	v, ok := c.tokens[name]
	return v, ok
}

func (c *ComputedStyle) length(p propID) Length { return c.v[p].len }
func (c *ComputedStyle) float(p propID) float64 { return c.v[p].num }
func (c *ComputedStyle) enum(p propID) int      { return int(c.v[p].num) }
func (c *ComputedStyle) color(p propID) Color   { return c.v[p].col }

// initialComputed is the computed style of an element with no declarations.
func initialComputed() *ComputedStyle {
	c := &ComputedStyle{}
	for i := range props {
		c.v[i] = props[i].init
	}
	return c
}

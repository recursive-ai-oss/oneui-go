package ui

import (
	"math"
	"strings"
)

type valKind uint8

const (
	vkNone valKind = iota
	vkNumber
	vkLength
	vkColor
	vkText
)

// StyleValue is the value of a style property for [Style.Set] and
// [Style.Token]: a number, a length, a colour or a keyword.
type StyleValue struct {
	kind valKind
	num  float64
	len  Length
	col  Color
	txt  string
}

// NumberValue is a plain number, for opacity, flex-grow, z-index and the
// like. Length properties read it as pixels.
func NumberValue(v float64) StyleValue { return StyleValue{kind: vkNumber, num: v} }

// LengthValue is a length.
func LengthValue(l Length) StyleValue { return StyleValue{kind: vkLength, len: l} }

// ColorValue is a colour.
func ColorValue(c Color) StyleValue { return StyleValue{kind: vkColor, col: c} }

// TextValue is a keyword or string: an enum name such as "space-between" or
// "SpaceBetween", a font family, a transition list.
func TextValue(s string) StyleValue { return StyleValue{kind: vkText, txt: s} }

// IsSet reports whether the value holds anything; the zero StyleValue does
// not.
func (v StyleValue) IsSet() bool { return v.kind != vkNone }

// Color returns the colour and true when the value is a colour.
func (v StyleValue) Color() (Color, bool) { return v.col, v.kind == vkColor }

// Length returns the length and true when the value is a length.
func (v StyleValue) Length() (Length, bool) { return v.len, v.kind == vkLength }

// String formats the value as CSS text.
func (v StyleValue) String() string {
	switch v.kind {
	case vkNumber:
		return fmtNum(v.num)
	case vkLength:
		return v.len.String()
	case vkColor:
		return v.col.String()
	case vkText:
		return v.txt
	}
	return ""
}

type propID int

// Property identifiers, in the order ComputedPropertyNames lists them.
const (
	pDisplay propID = iota
	pPosition
	pTop
	pRight
	pBottom
	pLeft
	pZIndex
	pDirection
	pWrap
	pGrow
	pShrink
	pBasis
	pOrder
	pJustify
	pAlignItems
	pAlignSelf
	pAlignContent
	pRowGap
	pColGap
	pWidth
	pHeight
	pMinW
	pMinH
	pMaxW
	pMaxH
	pOverflowX
	pOverflowY
	pBoxSizing
	pMarginT
	pMarginR
	pMarginB
	pMarginL
	pPaddingT
	pPaddingR
	pPaddingB
	pPaddingL
	pBorderT
	pBorderR
	pBorderB
	pBorderL
	pBorderColor
	pRadiusTL
	pRadiusTR
	pRadiusBR
	pRadiusBL
	pOutlineW
	pOutlineColor
	pOutlineOffset
	pOpacity
	pBgColor
	pBgImage
	pBgRepeat
	pBgSize
	pBgSizeW
	pBgSizeH
	pBgPosX
	pBgPosY
	pBgSlice
	pBgTint
	pBackdropBlur
	pShadowX
	pShadowY
	pShadowBlur
	pShadowSpread
	pShadowColor
	pTranslateX
	pTranslateY
	pRotate
	pScale
	pTransition
	pCursor
	pPointerEvents
	pVisibility
	pImageRendering
	pColor
	pFontFamily
	pFontSize
	pFontStyle
	pFontWeight
	pLetterSpacing
	pLineHeight
	pTextAlign
	pWhiteSpace
	numProps
)

type propDef struct {
	name      string
	kind      valKind  // vkNumber, vkLength, vkColor or vkText
	enum      []string // for enum properties, stored as an index in a number
	inherited bool
	init      StyleValue
}

func num(v float64) StyleValue  { return NumberValue(v) }
func ln(l Length) StyleValue    { return LengthValue(l) }
func col(c Color) StyleValue    { return ColorValue(c) }
func txt(s string) StyleValue   { return TextValue(s) }
func enumInit(i int) StyleValue { return NumberValue(float64(i)) }
func lenProp(n string, init Length) propDef {
	return propDef{name: n, kind: vkLength, init: ln(init)}
}

var props = [numProps]propDef{
	pDisplay:        {name: "display", kind: vkNumber, enum: displayNames, init: enumInit(0)},
	pPosition:       {name: "position", kind: vkNumber, enum: positionNames, init: enumInit(0)},
	pTop:            lenProp("top", Auto),
	pRight:          lenProp("right", Auto),
	pBottom:         lenProp("bottom", Auto),
	pLeft:           lenProp("left", Auto),
	pZIndex:         {name: "z-index", kind: vkNumber, init: num(0)},
	pDirection:      {name: "flex-direction", kind: vkNumber, enum: directionNames, init: enumInit(0)},
	pWrap:           {name: "flex-wrap", kind: vkNumber, enum: wrapNames, init: enumInit(0)},
	pGrow:           {name: "flex-grow", kind: vkNumber, init: num(0)},
	pShrink:         {name: "flex-shrink", kind: vkNumber, init: num(1)},
	pBasis:          lenProp("flex-basis", Auto),
	pOrder:          {name: "order", kind: vkNumber, init: num(0)},
	pJustify:        {name: "justify-content", kind: vkNumber, enum: alignNames, init: enumInit(int(AlignStart))},
	pAlignItems:     {name: "align-items", kind: vkNumber, enum: alignNames, init: enumInit(int(AlignStretch))},
	pAlignSelf:      {name: "align-self", kind: vkNumber, enum: alignNames, init: enumInit(int(AlignAuto))},
	pAlignContent:   {name: "align-content", kind: vkNumber, enum: alignNames, init: enumInit(int(AlignStretch))},
	pRowGap:         lenProp("row-gap", Px(0)),
	pColGap:         lenProp("column-gap", Px(0)),
	pWidth:          lenProp("width", Auto),
	pHeight:         lenProp("height", Auto),
	pMinW:           lenProp("min-width", Px(0)),
	pMinH:           lenProp("min-height", Px(0)),
	pMaxW:           lenProp("max-width", Auto),
	pMaxH:           lenProp("max-height", Auto),
	pOverflowX:      {name: "overflow-x", kind: vkNumber, enum: overflowNames, init: enumInit(0)},
	pOverflowY:      {name: "overflow-y", kind: vkNumber, enum: overflowNames, init: enumInit(0)},
	pBoxSizing:      {name: "box-sizing", kind: vkNumber, enum: boxSizingNames, init: enumInit(0)},
	pMarginT:        lenProp("margin-top", Px(0)),
	pMarginR:        lenProp("margin-right", Px(0)),
	pMarginB:        lenProp("margin-bottom", Px(0)),
	pMarginL:        lenProp("margin-left", Px(0)),
	pPaddingT:       lenProp("padding-top", Px(0)),
	pPaddingR:       lenProp("padding-right", Px(0)),
	pPaddingB:       lenProp("padding-bottom", Px(0)),
	pPaddingL:       lenProp("padding-left", Px(0)),
	pBorderT:        lenProp("border-top-width", Px(0)),
	pBorderR:        lenProp("border-right-width", Px(0)),
	pBorderB:        lenProp("border-bottom-width", Px(0)),
	pBorderL:        lenProp("border-left-width", Px(0)),
	pBorderColor:    {name: "border-color", kind: vkColor, init: col(Black)},
	pRadiusTL:       lenProp("border-top-left-radius", Px(0)),
	pRadiusTR:       lenProp("border-top-right-radius", Px(0)),
	pRadiusBR:       lenProp("border-bottom-right-radius", Px(0)),
	pRadiusBL:       lenProp("border-bottom-left-radius", Px(0)),
	pOutlineW:       lenProp("outline-width", Px(0)),
	pOutlineColor:   {name: "outline-color", kind: vkColor, init: col(Black)},
	pOutlineOffset:  lenProp("outline-offset", Px(0)),
	pOpacity:        {name: "opacity", kind: vkNumber, init: num(1)},
	pBgColor:        {name: "background-color", kind: vkColor, init: col(Transparent)},
	pBgImage:        {name: "background-image", kind: vkText, init: txt("")},
	pBgRepeat:       {name: "background-repeat", kind: vkNumber, enum: bgRepeatNames, init: enumInit(0)},
	pBgSize:         {name: "background-size", kind: vkNumber, enum: bgSizeNames, init: enumInit(0)},
	pBgSizeW:        lenProp("background-size-width", Auto),
	pBgSizeH:        lenProp("background-size-height", Auto),
	pBgPosX:         lenProp("background-position-x", Px(0)),
	pBgPosY:         lenProp("background-position-y", Px(0)),
	pBgSlice:        lenProp("background-slice", Px(0)),
	pBgTint:         {name: "background-tint", kind: vkColor, init: col(White)},
	pBackdropBlur:   lenProp("backdrop-blur", Px(0)),
	pShadowX:        lenProp("shadow-x", Px(0)),
	pShadowY:        lenProp("shadow-y", Px(0)),
	pShadowBlur:     lenProp("shadow-blur", Px(0)),
	pShadowSpread:   lenProp("shadow-spread", Px(0)),
	pShadowColor:    {name: "shadow-color", kind: vkColor, init: col(Transparent)},
	pTranslateX:     lenProp("translate-x", Px(0)),
	pTranslateY:     lenProp("translate-y", Px(0)),
	pRotate:         {name: "rotate", kind: vkNumber, init: num(0)},
	pScale:          {name: "scale", kind: vkNumber, init: num(1)},
	pTransition:     {name: "transition", kind: vkText, init: txt("")},
	pCursor:         {name: "cursor", kind: vkNumber, enum: cursorNames, inherited: true, init: enumInit(int(CursorAuto))},
	pPointerEvents:  {name: "pointer-events", kind: vkNumber, enum: pointerEventsNames, inherited: true, init: enumInit(0)},
	pVisibility:     {name: "visibility", kind: vkNumber, enum: visibilityNames, inherited: true, init: enumInit(0)},
	pImageRendering: {name: "image-rendering", kind: vkNumber, enum: imageRenderingNames, inherited: true, init: enumInit(0)},
	pColor:          {name: "color", kind: vkColor, inherited: true, init: col(Black)},
	pFontFamily:     {name: "font-family", kind: vkText, inherited: true, init: txt("")},
	pFontSize:       {name: "font-size", kind: vkLength, inherited: true, init: ln(Px(16))},
	pFontStyle:      {name: "font-style", kind: vkNumber, enum: fontStyleNames, inherited: true, init: enumInit(0)},
	pFontWeight:     {name: "font-weight", kind: vkNumber, inherited: true, init: num(400)},
	pLetterSpacing:  {name: "letter-spacing", kind: vkLength, inherited: true, init: ln(Px(0))},
	pLineHeight:     {name: "line-height", kind: vkLength, inherited: true, init: ln(Auto)},
	pTextAlign:      {name: "text-align", kind: vkNumber, enum: textAlignNames, inherited: true, init: enumInit(0)},
	pWhiteSpace:     {name: "white-space", kind: vkNumber, enum: whiteSpaceNames, inherited: true, init: enumInit(0)},
}

var propByName = func() map[string]propID {
	m := make(map[string]propID, numProps)
	for i, d := range props {
		m[d.name] = propID(i)
	}
	return m
}()

// ComputedPropertyNames lists the CSS names [ComputedStyle.Get] answers, in
// a fixed order.
func ComputedPropertyNames() []string {
	out := make([]string, numProps)
	for i, d := range props {
		out[i] = d.name
	}
	return out
}

// format renders a stored value of property p as CSS text.
func (p propDef) format(v StyleValue) string {
	if p.enum != nil && v.kind == vkNumber {
		i := int(v.num)
		if i >= 0 && i < len(p.enum) {
			return cssName(p.enum[i])
		}
	}
	return v.String()
}

// coerce checks that v suits property p and converts it to the stored form.
func (p propDef) coerce(v StyleValue) (StyleValue, error) {
	switch p.kind {
	case vkLength:
		switch v.kind {
		case vkLength:
			return v, nil
		case vkNumber:
			return ln(Px(v.num)), nil
		case vkText:
			if l, err := ParseLength(v.txt); err == nil {
				return ln(l), nil
			}
		}
	case vkColor:
		switch v.kind {
		case vkColor:
			return v, nil
		case vkText:
			if c, err := Hex(v.txt); err == nil {
				return col(c), nil
			}
		}
	case vkText:
		if v.kind == vkText {
			return v, nil
		}
		if v.kind == vkNumber {
			return txt(v.String()), nil
		}
	case vkNumber:
		switch v.kind {
		case vkNumber:
			if math.IsNaN(v.num) || math.IsInf(v.num, 0) {
				break
			}
			return v, nil
		case vkText:
			if p.enum != nil {
				for i, n := range p.enum {
					if strings.EqualFold(n, v.txt) || cssName(n) == strings.ToLower(v.txt) {
						return enumInit(i), nil
					}
				}
				return StyleValue{}, styleErr("%s: %q is not one of %s", p.name, v.txt, strings.Join(p.enum, ", "))
			}
		}
	}
	return StyleValue{}, styleErr("%s does not take the value %q (%s)", p.name, v.String(), kindName(v.kind))
}

func kindName(k valKind) string {
	switch k {
	case vkNumber:
		return "number"
	case vkLength:
		return "length"
	case vkColor:
		return "colour"
	case vkText:
		return "text"
	}
	return "nothing"
}

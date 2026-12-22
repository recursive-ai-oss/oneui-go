package ui

import "strings"

func parseEnum[T ~uint8](typ string, names []string, s string) (T, error) {
	if i, ok := enumParse(names, s); ok {
		return T(i), nil
	}
	return 0, parseEnumErr(typ, s, names)
}

// Align positions items along an axis: justify-content and align-content
// use the Space* values, align-items and align-self the rest.
type Align uint8

// Align values.
const (
	// AlignAuto defers to the container (align-self) or to the default
	// (stretch for align-items, start for justify-content).
	AlignAuto Align = iota
	AlignStart
	AlignEnd
	AlignCenter
	AlignStretch
	// AlignBaseline aligns like AlignStart for elements without text.
	AlignBaseline
	AlignSpaceBetween
	AlignSpaceAround
	AlignSpaceEvenly
)

var alignNames = []string{"Auto", "Start", "End", "Center", "Stretch", "Baseline", "SpaceBetween", "SpaceAround", "SpaceEvenly"}

func (v Align) String() string { return enumString(alignNames, int(v), "Align") }

// ParseAlign parses a name such as "SpaceBetween", ignoring case.
func ParseAlign(s string) (Align, error) { return parseEnum[Align]("Align", alignNames, s) }

// AnchorPoint names where [Style.Anchor] pins an element.
type AnchorPoint uint8

// AnchorPoint values.
const (
	AnchorTopLeft AnchorPoint = iota
	AnchorTop
	AnchorTopRight
	AnchorLeft
	AnchorCenter
	AnchorRight
	AnchorBottomLeft
	AnchorBottom
	AnchorBottomRight
	// AnchorFill stretches the element over the whole container.
	AnchorFill
)

var anchorNames = []string{"TopLeft", "Top", "TopRight", "Left", "Center", "Right", "BottomLeft", "Bottom", "BottomRight", "Fill"}

func (v AnchorPoint) String() string { return enumString(anchorNames, int(v), "AnchorPoint") }

// ParseAnchorPoint parses a name such as "TopLeft", ignoring case.
func ParseAnchorPoint(s string) (AnchorPoint, error) {
	return parseEnum[AnchorPoint]("AnchorPoint", anchorNames, s)
}

// BackgroundRepeat is background-repeat.
type BackgroundRepeat uint8

// BackgroundRepeat values.
const (
	BackgroundNoRepeat BackgroundRepeat = iota
	BackgroundRepeatBoth
	BackgroundRepeatX
	BackgroundRepeatY
)

var bgRepeatNames = []string{"NoRepeat", "Repeat", "RepeatX", "RepeatY"}

func (v BackgroundRepeat) String() string {
	return enumString(bgRepeatNames, int(v), "BackgroundRepeat")
}

// ParseBackgroundRepeat parses a name such as "NoRepeat", ignoring case.
func ParseBackgroundRepeat(s string) (BackgroundRepeat, error) {
	return parseEnum[BackgroundRepeat]("BackgroundRepeat", bgRepeatNames, s)
}

// BackgroundSizing is the keyword form of background-size.
type BackgroundSizing uint8

// BackgroundSizing values.
const (
	BackgroundFill BackgroundSizing = iota
	BackgroundAuto
	BackgroundCover
	BackgroundContain
)

var bgSizeNames = []string{"Fill", "Auto", "Cover", "Contain"}

func (v BackgroundSizing) String() string {
	return enumString(bgSizeNames, int(v), "BackgroundSizing")
}

// ParseBackgroundSizing parses a name such as "Cover", ignoring case.
func ParseBackgroundSizing(s string) (BackgroundSizing, error) {
	return parseEnum[BackgroundSizing]("BackgroundSizing", bgSizeNames, s)
}

// BoxSizing is box-sizing.
type BoxSizing uint8

// BoxSizing values.
const (
	// BoxSizingBorder makes width and height include padding and border (default).
	BoxSizingBorder BoxSizing = iota
	// BoxSizingContent makes width and height the content size alone.
	BoxSizingContent
)

var boxSizingNames = []string{"BorderBox", "ContentBox"}

func (v BoxSizing) String() string { return enumString(boxSizingNames, int(v), "BoxSizing") }

// ParseBoxSizing parses "BorderBox" or "ContentBox", ignoring case.
func ParseBoxSizing(s string) (BoxSizing, error) {
	return parseEnum[BoxSizing]("BoxSizing", boxSizingNames, s)
}

// CursorShape is the mouse cursor an element asks for: the keywords of CSS
// Basic User Interface Module Level 4 section 5.1, where [CursorHand] is the
// pointer keyword. The property is inherited and starts as [CursorAuto].
type CursorShape uint8

// CursorShape values. Each is the CSS keyword of the same name, except
// CursorHand (pointer).
const (
	CursorDefault CursorShape = iota
	CursorHand
	CursorText
	CursorGrab
	CursorNotAllowed
	CursorAuto
	CursorNone
	CursorContextMenu
	CursorHelp
	CursorProgress
	CursorWait
	CursorCell
	CursorCrosshair
	CursorVerticalText
	CursorAlias
	CursorCopy
	CursorMove
	CursorNoDrop
	CursorGrabbing
	CursorAllScroll
	CursorColResize
	CursorRowResize
	CursorNResize
	CursorEResize
	CursorSResize
	CursorWResize
	CursorNeResize
	CursorNwResize
	CursorSeResize
	CursorSwResize
	CursorEwResize
	CursorNsResize
	CursorNeswResize
	CursorNwseResize
	CursorZoomIn
	CursorZoomOut
)

var cursorNames = []string{"Default", "Hand", "Text", "Grab", "NotAllowed", "Auto", "None", "ContextMenu", "Help", "Progress", "Wait", "Cell", "Crosshair", "VerticalText", "Alias", "Copy", "Move", "NoDrop", "Grabbing", "AllScroll", "ColResize", "RowResize", "NResize", "EResize", "SResize", "WResize", "NeResize", "NwResize", "SeResize", "SwResize", "EwResize", "NsResize", "NeswResize", "NwseResize", "ZoomIn", "ZoomOut"}

func (v CursorShape) String() string { return enumString(cursorNames, int(v), "CursorShape") }

// ParseCursorShape parses a name such as "Hand" or a CSS keyword such as
// "not-allowed" or "pointer", ignoring case.
func ParseCursorShape(s string) (CursorShape, error) {
	if i, ok := enumParse(cursorNames, s); ok {
		return CursorShape(i), nil
	}
	if strings.EqualFold(s, "pointer") {
		return CursorHand, nil
	}
	for i, n := range cursorNames {
		if strings.EqualFold(cssName(n), s) {
			return CursorShape(i), nil
		}
	}
	return 0, parseEnumErr("CursorShape", s, cursorNames)
}

// DisplayMode is display.
type DisplayMode uint8

// DisplayMode values.
const (
	// DisplayFlex lays children out as a flex container (default).
	DisplayFlex DisplayMode = iota
	// DisplayNone removes the element and its subtree from layout, painting
	// and hit testing.
	DisplayNone
)

var displayNames = []string{"Flex", "None"}

func (v DisplayMode) String() string { return enumString(displayNames, int(v), "DisplayMode") }

// ParseDisplayMode parses "Flex" or "None", ignoring case.
func ParseDisplayMode(s string) (DisplayMode, error) {
	return parseEnum[DisplayMode]("DisplayMode", displayNames, s)
}

// FlexDirection is flex-direction.
type FlexDirection uint8

// FlexDirection values.
const (
	DirectionRow FlexDirection = iota
	DirectionRowReverse
	DirectionColumn
	DirectionColumnReverse
)

var directionNames = []string{"Row", "RowReverse", "Column", "ColumnReverse"}

func (v FlexDirection) String() string { return enumString(directionNames, int(v), "FlexDirection") }

// ParseFlexDirection parses a name such as "RowReverse", ignoring case.
func ParseFlexDirection(s string) (FlexDirection, error) {
	return parseEnum[FlexDirection]("FlexDirection", directionNames, s)
}

// FlexWrap is flex-wrap.
type FlexWrap uint8

// FlexWrap values.
const (
	WrapNone FlexWrap = iota
	WrapLines
	WrapReverse
)

var wrapNames = []string{"NoWrap", "Wrap", "WrapReverse"}

func (v FlexWrap) String() string { return enumString(wrapNames, int(v), "FlexWrap") }

// ParseFlexWrap parses "NoWrap", "Wrap" or "WrapReverse", ignoring case.
func ParseFlexWrap(s string) (FlexWrap, error) { return parseEnum[FlexWrap]("FlexWrap", wrapNames, s) }

// FontStyle is font-style.
type FontStyle uint8

// FontStyle values.
const (
	FontNormal FontStyle = iota
	FontItalic
)

var fontStyleNames = []string{"Normal", "Italic"}

func (v FontStyle) String() string { return enumString(fontStyleNames, int(v), "FontStyle") }

// ParseFontStyle parses "Normal" or "Italic", ignoring case.
func ParseFontStyle(s string) (FontStyle, error) {
	return parseEnum[FontStyle]("FontStyle", fontStyleNames, s)
}

// ImageRendering is image-rendering.
type ImageRendering uint8

// ImageRendering values.
const (
	// RenderSmooth filters images when scaling (default).
	RenderSmooth ImageRendering = iota
	// RenderPixelated scales with nearest-neighbour sampling.
	RenderPixelated
)

var imageRenderingNames = []string{"Auto", "Pixelated"}

func (v ImageRendering) String() string {
	return enumString(imageRenderingNames, int(v), "ImageRendering")
}

// ParseImageRendering parses "Auto" or "Pixelated", ignoring case.
func ParseImageRendering(s string) (ImageRendering, error) {
	return parseEnum[ImageRendering]("ImageRendering", imageRenderingNames, s)
}

// NavDirection is a focus navigation request.
type NavDirection uint8

// NavDirection values.
const (
	NavUp NavDirection = iota
	NavDown
	NavLeft
	NavRight
	// NavNext moves along the tab order.
	NavNext
	// NavPrevious moves against the tab order.
	NavPrevious
)

var navNames = []string{"Up", "Down", "Left", "Right", "Next", "Previous"}

func (v NavDirection) String() string { return enumString(navNames, int(v), "NavDirection") }

// ParseNavDirection parses a name such as "Next", ignoring case.
func ParseNavDirection(s string) (NavDirection, error) {
	return parseEnum[NavDirection]("NavDirection", navNames, s)
}

// OverflowMode is overflow-x or overflow-y.
type OverflowMode uint8

// OverflowMode values.
const (
	OverflowVisible OverflowMode = iota
	// OverflowHidden clips the content; code can still scroll it.
	OverflowHidden
	// OverflowScroll clips and scrolls on wheel input.
	OverflowScroll
	// OverflowAuto behaves like OverflowScroll.
	OverflowAuto
)

var overflowNames = []string{"Visible", "Hidden", "Scroll", "Auto"}

func (v OverflowMode) String() string { return enumString(overflowNames, int(v), "OverflowMode") }

// ParseOverflowMode parses a name such as "Hidden", ignoring case.
func ParseOverflowMode(s string) (OverflowMode, error) {
	return parseEnum[OverflowMode]("OverflowMode", overflowNames, s)
}

// clips reports whether the mode clips its content (and is a scroll
// container for code-driven scrolling).
func (v OverflowMode) clips() bool { return v != OverflowVisible }

// PointerEvents is pointer-events.
type PointerEvents uint8

// PointerEvents values.
const (
	PointerAuto PointerEvents = iota
	// PointerNone makes the element transparent to the pointer.
	PointerNone
)

var pointerEventsNames = []string{"Auto", "None"}

func (v PointerEvents) String() string {
	return enumString(pointerEventsNames, int(v), "PointerEvents")
}

// ParsePointerEvents parses "Auto" or "None", ignoring case.
func ParsePointerEvents(s string) (PointerEvents, error) {
	return parseEnum[PointerEvents]("PointerEvents", pointerEventsNames, s)
}

// PositionMode is position. Every element is positioned relative to its
// parent's box by default, so an Absolute element's offsets measure from
// its parent.
type PositionMode uint8

// PositionMode values.
const (
	PositionRelative PositionMode = iota
	PositionAbsolute
	// PositionFixed measures offsets from the screen.
	PositionFixed
)

var positionNames = []string{"Relative", "Absolute", "Fixed"}

func (v PositionMode) String() string { return enumString(positionNames, int(v), "PositionMode") }

// ParsePositionMode parses a name such as "Absolute", ignoring case.
func ParsePositionMode(s string) (PositionMode, error) {
	return parseEnum[PositionMode]("PositionMode", positionNames, s)
}

// TextAlignment is text-align.
type TextAlignment uint8

// TextAlignment values.
const (
	TextStart TextAlignment = iota
	TextEnd
	TextCenter
)

var textAlignNames = []string{"Start", "End", "Center"}

func (v TextAlignment) String() string { return enumString(textAlignNames, int(v), "TextAlignment") }

// ParseTextAlignment parses "Start", "End" or "Center", ignoring case.
func ParseTextAlignment(s string) (TextAlignment, error) {
	return parseEnum[TextAlignment]("TextAlignment", textAlignNames, s)
}

// TileAxes says along which axes a draw command repeats its image.
type TileAxes uint8

// TileAxes values.
const (
	TileNone TileAxes = iota
	TileX
	TileY
)

var tileNames = []string{"None", "X", "Y"}

func (v TileAxes) String() string { return enumString(tileNames, int(v), "TileAxes") }

// VisibilityMode is visibility.
type VisibilityMode uint8

// VisibilityMode values.
const (
	VisibilityVisible VisibilityMode = iota
	// VisibilityHidden keeps the layout space but paints nothing and takes
	// no pointer input.
	VisibilityHidden
)

var visibilityNames = []string{"Visible", "Hidden"}

func (v VisibilityMode) String() string {
	return enumString(visibilityNames, int(v), "VisibilityMode")
}

// ParseVisibilityMode parses "Visible" or "Hidden", ignoring case.
func ParseVisibilityMode(s string) (VisibilityMode, error) {
	return parseEnum[VisibilityMode]("VisibilityMode", visibilityNames, s)
}

// WhiteSpace is white-space.
type WhiteSpace uint8

// WhiteSpace values.
const (
	// WhiteSpaceNormal wraps at spaces and treats a newline as a space.
	WhiteSpaceNormal WhiteSpace = iota
	// WhiteSpaceNoWrap keeps one line however long.
	WhiteSpaceNoWrap
	// WhiteSpacePre keeps newlines and does not wrap.
	WhiteSpacePre
)

var whiteSpaceNames = []string{"Normal", "NoWrap", "Pre"}

func (v WhiteSpace) String() string { return enumString(whiteSpaceNames, int(v), "WhiteSpace") }

// ParseWhiteSpace parses "Normal", "NoWrap" or "Pre", ignoring case.
func ParseWhiteSpace(s string) (WhiteSpace, error) {
	return parseEnum[WhiteSpace]("WhiteSpace", whiteSpaceNames, s)
}

// KeyModifiers is a set of held modifier keys.
type KeyModifiers uint8

// KeyModifiers flags.
const (
	ModNone  KeyModifiers = 0
	ModShift KeyModifiers = 1 << iota >> 1
	ModCtrl
	ModAlt
	ModMeta
)

// String lists the held modifiers, "Shift, Ctrl", or "None".
func (m KeyModifiers) String() string {
	if m == 0 {
		return "None"
	}
	var p []string
	for _, f := range []struct {
		m KeyModifiers
		n string
	}{{ModShift, "Shift"}, {ModCtrl, "Ctrl"}, {ModAlt, "Alt"}, {ModMeta, "Meta"}} {
		if m&f.m != 0 {
			p = append(p, f.n)
		}
	}
	return strings.Join(p, ", ")
}

// ParseKeyModifier parses one of "None", "Shift", "Ctrl", "Alt", "Meta".
func ParseKeyModifier(s string) (KeyModifiers, error) {
	switch strings.ToLower(s) {
	case "none":
		return ModNone, nil
	case "shift":
		return ModShift, nil
	case "ctrl":
		return ModCtrl, nil
	case "alt":
		return ModAlt, nil
	case "meta":
		return ModMeta, nil
	}
	return 0, argErr("key modifier %q", s)
}

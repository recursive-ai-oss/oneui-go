package ui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Sentinel errors. Functions wrap them with detail, so test with
// [errors.Is].
var (
	// ErrInvalidArgument reports a value outside what a function accepts: a
	// malformed colour, a non-positive viewport, a negative duration.
	ErrInvalidArgument = errors.New("ui: invalid argument")
	// ErrStyle reports a style declaration that cannot apply: an unknown
	// property, a value of the wrong type, a token name without the leading
	// "--".
	ErrStyle = errors.New("ui: invalid style")
	// ErrTree reports a structural mistake in the element tree: adding a
	// child that already has a parent, adding an element to itself or to its
	// own descendant, an index out of range.
	ErrTree = errors.New("ui: invalid tree operation")
	// ErrTween reports a tween handle used wrongly: a finished or cancelled
	// handle, a child controlled on its own, a group joined after it started.
	ErrTween = errors.New("ui: invalid tween operation")
	// ErrSelector reports a selector that does not parse.
	ErrSelector = errors.New("ui: invalid selector")
)

func argErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf(format, a...))
}

func styleErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrStyle, fmt.Sprintf(format, a...))
}

func treeErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrTree, fmt.Sprintf(format, a...))
}

// fmtNum formats a number the way CSS serialises one: shortest form, no
// exponent for ordinary magnitudes.
func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// LengthUnit is the unit of a [Length].
type LengthUnit uint8

// Length units.
const (
	// UnitAuto is the keyword auto; the value is ignored.
	UnitAuto LengthUnit = iota
	// UnitPx is CSS pixels, independent of the viewport scale.
	UnitPx
	// UnitPercent is a percentage of the containing size.
	UnitPercent
	// UnitUI is a scale-aware unit: Value × the viewport scale in pixels.
	UnitUI
)

var lengthUnitNames = []string{"Auto", "Px", "Percent", "Ui"}

// String returns the unit's name: "Auto", "Px", "Percent" or "Ui".
func (u LengthUnit) String() string { return enumString(lengthUnitNames, int(u), "LengthUnit") }

// Length is a size: a number with a unit, or auto. The zero Length is auto.
type Length struct {
	Value float64
	Unit  LengthUnit
}

// Auto is the keyword length auto.
var Auto = Length{}

// Px returns v CSS pixels.
func Px(v float64) Length { return Length{v, UnitPx} }

// Percent returns v percent of the containing size.
func Percent(v float64) Length { return Length{v, UnitPercent} }

// Units returns v scale-aware units: v × the viewport scale pixels.
func Units(v float64) Length { return Length{v, UnitUI} }

// IsAuto reports whether the length is the keyword auto.
func (l Length) IsAuto() bool { return l.Unit == UnitAuto }

// String formats the length as CSS text: "12px", "50%", "2ui" or "auto".
func (l Length) String() string {
	switch l.Unit {
	case UnitPx:
		return fmtNum(l.Value) + "px"
	case UnitPercent:
		return fmtNum(l.Value) + "%"
	case UnitUI:
		return fmtNum(l.Value) + "ui"
	}
	return "auto"
}

// ParseLength parses "auto", "12px", "50%", "2ui" or a bare number (pixels).
func ParseLength(s string) (Length, error) {
	s = strings.TrimSpace(s)
	if s == "auto" {
		return Auto, nil
	}
	unit := UnitPx
	num := s
	switch {
	case strings.HasSuffix(s, "px"):
		num = s[:len(s)-2]
	case strings.HasSuffix(s, "%"):
		num, unit = s[:len(s)-1], UnitPercent
	case strings.HasSuffix(s, "ui"):
		num, unit = s[:len(s)-2], UnitUI
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return Auto, argErr("length %q", s)
	}
	return Length{v, unit}, nil
}

// Color is a non-premultiplied 8-bit RGBA colour. The zero Color is
// transparent black.
type Color struct{ R, G, B, A uint8 }

// Predefined colours.
var (
	Black       = Color{0, 0, 0, 255}
	White       = Color{255, 255, 255, 255}
	Transparent = Color{}
)

// Hex parses "#rgb", "#rgba", "#rrggbb" or "#rrggbbaa". The leading "#" is
// required. A malformed text returns [ErrInvalidArgument].
func Hex(text string) (Color, error) {
	if len(text) == 0 || text[0] != '#' {
		return Color{}, argErr("colour %q must start with #", text)
	}
	h := text[1:]
	if n := len(h); n != 3 && n != 4 && n != 6 && n != 8 {
		return Color{}, argErr("colour %q has %d digits; want 3, 4, 6 or 8", text, len(h))
	}
	var d [8]uint8
	for i := 0; i < len(h); i++ {
		v, ok := hexVal(h[i])
		if !ok {
			return Color{}, argErr("colour %q has a non-hex digit", text)
		}
		d[i] = v
	}
	if len(h) <= 4 {
		c := Color{d[0] * 17, d[1] * 17, d[2] * 17, 255}
		if len(h) == 4 {
			c.A = d[3] * 17
		}
		return c, nil
	}
	c := Color{d[0]<<4 | d[1], d[2]<<4 | d[3], d[4]<<4 | d[5], 255}
	if len(h) == 8 {
		c.A = d[6]<<4 | d[7]
	}
	return c, nil
}

func hexVal(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

// RGB returns the opaque colour 0xRRGGBB.
func RGB(rgb uint32) Color {
	return Color{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
}

// RGBA returns the colour 0xRRGGBBAA.
func RGBA(rgba uint32) Color {
	return Color{uint8(rgba >> 24), uint8(rgba >> 16), uint8(rgba >> 8), uint8(rgba)}
}

// WithOpacity returns c with its alpha multiplied by f, clamped to 0..1 and
// rounded to the nearest byte.
func (c Color) WithOpacity(f float64) Color {
	if f < 0 || math.IsNaN(f) {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	c.A = uint8(math.Floor(float64(c.A)*f + 0.5))
	return c
}

// String formats the colour as "#rrggbb", or "#rrggbbaa" when not opaque.
func (c Color) String() string {
	const hx = "0123456789abcdef"
	b := []byte{'#', hx[c.R>>4], hx[c.R&15], hx[c.G>>4], hx[c.G&15], hx[c.B>>4], hx[c.B&15]}
	if c.A != 255 {
		b = append(b, hx[c.A>>4], hx[c.A&15])
	}
	return string(b)
}

// Rect is an axis-aligned rectangle in pixels.
type Rect struct{ X, Y, W, H float64 }

// Right returns X+W.
func (r Rect) Right() float64 { return r.X + r.W }

// Bottom returns Y+H.
func (r Rect) Bottom() float64 { return r.Y + r.H }

// Contains reports whether the point is inside; the right and bottom edges
// are outside (half-open).
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && y >= r.Y && x < r.Right() && y < r.Bottom()
}

// Intersect returns the overlap of r and o, or the zero Rect when they do
// not overlap (touching edges do not overlap).
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := math.Max(r.X, o.X), math.Max(r.Y, o.Y)
	x1, y1 := math.Min(r.Right(), o.Right()), math.Min(r.Bottom(), o.Bottom())
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// IsEmpty reports whether the rectangle has no area.
func (r Rect) IsEmpty() bool { return r.W <= 0 || r.H <= 0 }

// Edges holds one number per side, for margins, paddings and border widths.
type Edges struct{ Left, Top, Right, Bottom float64 }

// IsZero reports whether all four sides are zero.
func (e Edges) IsZero() bool { return e == Edges{} }

// CornerRadii holds one radius per corner.
type CornerRadii struct{ TopLeft, TopRight, BottomRight, BottomLeft float64 }

// IsZero reports whether all four radii are zero.
func (r CornerRadii) IsZero() bool { return r == CornerRadii{} }

// Point is a position or offset in pixels.
type Point struct{ X, Y float64 }

// enumString names an enum value; out of range values print as "Type(n)".
func enumString(names []string, i int, typ string) string {
	if i >= 0 && i < len(names) {
		return names[i]
	}
	return typ + "(" + strconv.Itoa(i) + ")"
}

// enumParse finds a name ignoring case.
func enumParse(names []string, s string) (int, bool) {
	for i, n := range names {
		if strings.EqualFold(n, s) {
			return i, true
		}
	}
	return 0, false
}

// cssName converts an enum name to its CSS keyword: SpaceBetween becomes
// "space-between", NoWrap becomes "nowrap".
func cssName(name string) string {
	if name == "NoWrap" {
		return "nowrap"
	}
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func parseEnumErr(typ, s string, names []string) error {
	return argErr("%s %q; want one of %s", typ, s, strings.Join(names, ", "))
}

// ParseLengthUnit parses a unit name ("Auto", "Px", "Percent", "Ui"), ignoring case.
func ParseLengthUnit(s string) (LengthUnit, error) {
	return parseEnum[LengthUnit]("LengthUnit", lengthUnitNames, s)
}

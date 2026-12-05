package ui

import "math"

// WCAG 2.x contrast thresholds.
const (
	// ContrastTextAA is the minimum contrast ratio for normal-size text
	// (WCAG 2.x success criterion 1.4.3).
	ContrastTextAA = 4.5
	// ContrastIndicatorAA is the minimum for large text and user interface
	// components (success criteria 1.4.3 and 1.4.11).
	ContrastIndicatorAA = 3.0
)

// Luminance returns the WCAG 2.x relative luminance of c, 0 (black) to 1
// (white). Alpha is ignored.
func Luminance(c Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// ContrastRatio returns the WCAG 2.x contrast ratio of fg on bg, 1 to 21.
// A translucent fg is composited over bg first.
func ContrastRatio(fg, bg Color) float64 {
	if fg.A != 255 {
		fg = Over(fg, bg)
	}
	a, b := Luminance(fg), Luminance(bg)
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

// MixColor blends a toward b by t (0 gives a, 1 gives b), channel by
// channel, and returns an opaque colour.
func MixColor(a, b Color, t float64) Color {
	m := func(x, y uint8) uint8 {
		return uint8(math.Max(0, math.Min(255, math.Floor(float64(x)+(float64(y)-float64(x))*t+0.5))))
	}
	return Color{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// Over composites top over bottom and returns an opaque colour; the alpha
// of bottom is ignored.
func Over(top, bottom Color) Color {
	f := float64(top.A) / 255
	m := func(x, y uint8) uint8 { return uint8(math.Floor(float64(x)*f + float64(y)*(1-f) + 0.5)) }
	return Color{m(top.R, bottom.R), m(top.G, bottom.G), m(top.B, bottom.B), 255}
}

// WorstContrast returns the lowest contrast ratio of c over the backgrounds,
// or 21 when there are none.
func WorstContrast(c Color, backgrounds ...Color) float64 {
	w := 21.0
	for _, bg := range backgrounds {
		w = math.Min(w, ContrastRatio(c, bg))
	}
	return w
}

// EnsureContrast returns c when it already reaches minimum against every
// background. Otherwise it returns the nearest colour on the line toward
// black or white that reaches max(minimum, repairTo) against all of them;
// if neither end can, it returns whichever of black and white contrasts
// better. Pass repairTo of 0 to repair only up to minimum, or a larger
// value to leave a margin.
func EnsureContrast(c Color, backgrounds []Color, minimum, repairTo float64) Color {
	if WorstContrast(c, backgrounds...) >= minimum {
		return c
	}
	target := math.Max(minimum, repairTo)
	best, bestStep := Color{}, 1<<30
	for _, end := range []Color{Black, White} {
		for i := 1; i <= 255; i++ {
			cand := MixColor(c, end, float64(i)/255)
			if WorstContrast(cand, backgrounds...) >= target {
				if i < bestStep {
					best, bestStep = cand, i
				}
				break
			}
		}
	}
	if bestStep < 1<<30 {
		return best
	}
	if WorstContrast(Black, backgrounds...) >= WorstContrast(White, backgrounds...) {
		return Black
	}
	return White
}

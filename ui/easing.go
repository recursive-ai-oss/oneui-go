package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// EasingFamily is the shape of a named easing curve.
type EasingFamily uint8

// EasingFamily values.
const (
	FamilySine EasingFamily = iota
	FamilyQuad
	FamilyCubic
	FamilyQuart
	FamilyQuint
	FamilyExpo
	FamilyCirc
	FamilyBack
	FamilyElastic
	FamilyBounce
)

var familyNames = []string{"Sine", "Quad", "Cubic", "Quart", "Quint", "Expo", "Circ", "Back", "Elastic", "Bounce"}

func (f EasingFamily) String() string { return enumString(familyNames, int(f), "EasingFamily") }

// ParseEasingFamily parses a name such as "Cubic", ignoring case.
func ParseEasingFamily(s string) (EasingFamily, error) {
	return parseEnum[EasingFamily]("EasingFamily", familyNames, s)
}

// EasingMode says which end of a family's curve is eased.
type EasingMode uint8

// EasingMode values.
const (
	ModeIn EasingMode = iota
	ModeOut
	ModeInOut
)

var modeNames = []string{"In", "Out", "InOut"}

func (m EasingMode) String() string { return enumString(modeNames, int(m), "EasingMode") }

// ParseEasingMode parses "In", "Out" or "InOut", ignoring case.
func ParseEasingMode(s string) (EasingMode, error) {
	return parseEnum[EasingMode]("EasingMode", modeNames, s)
}

// StepJump is the jump term of a steps() easing (CSS Easing Functions
// Level 1, section 2.3).
type StepJump uint8

// StepJump values.
const (
	// JumpEnd holds each value to the end of its interval (the default).
	JumpEnd StepJump = iota
	// JumpStart jumps at the start of each interval.
	JumpStart
	// JumpNone has no jump at either end; needs at least two steps.
	JumpNone
	// JumpBoth jumps at both ends.
	JumpBoth
)

var jumpNames = []string{"End", "Start", "None", "Both"}

func (j StepJump) String() string { return enumString(jumpNames, int(j), "StepJump") }

// ParseStepJump parses "End", "Start", "None" or "Both", ignoring case.
func ParseStepJump(s string) (StepJump, error) { return parseEnum[StepJump]("StepJump", jumpNames, s) }

// MaxEasingSteps is the largest step count a steps() easing accepts.
const MaxEasingSteps = 4096

type easingKind uint8

const (
	easeLinear easingKind = iota
	easeBezier
	easeSteps
	easeNamed
)

// Easing maps linear progress to eased progress. It is a comparable value;
// the zero Easing is linear. Cubic Bézier and steps curves follow CSS Easing
// Functions Level 1, including extrapolation outside 0..1 for Bézier curves.
// Named curves (In/Out/InOut of Sine, Quad, Cubic, Quart, Quint, Expo, Circ,
// Back, Elastic and Bounce) hold their end values outside 0..1.
type Easing struct {
	kind           easingKind
	x1, y1, x2, y2 float64
	steps          int
	jump           StepJump
	family         EasingFamily
	mode           EasingMode
}

// CSS keyword curves and the step keywords.
var (
	Linear    = Easing{}
	Ease      = bezierUnchecked(0.25, 0.1, 0.25, 1)
	EaseIn    = bezierUnchecked(0.42, 0, 1, 1)
	EaseOut   = bezierUnchecked(0, 0, 0.58, 1)
	EaseInOut = bezierUnchecked(0.42, 0, 0.58, 1)
	StepStart = Easing{kind: easeSteps, steps: 1, jump: JumpStart}
	StepEnd   = Easing{kind: easeSteps, steps: 1, jump: JumpEnd}
)

// The named in/out/in-out curves.
var (
	InSine, OutSine, InOutSine          = Of(FamilySine, ModeIn), Of(FamilySine, ModeOut), Of(FamilySine, ModeInOut)
	InQuad, OutQuad, InOutQuad          = Of(FamilyQuad, ModeIn), Of(FamilyQuad, ModeOut), Of(FamilyQuad, ModeInOut)
	InCubic, OutCubic, InOutCubic       = Of(FamilyCubic, ModeIn), Of(FamilyCubic, ModeOut), Of(FamilyCubic, ModeInOut)
	InQuart, OutQuart, InOutQuart       = Of(FamilyQuart, ModeIn), Of(FamilyQuart, ModeOut), Of(FamilyQuart, ModeInOut)
	InQuint, OutQuint, InOutQuint       = Of(FamilyQuint, ModeIn), Of(FamilyQuint, ModeOut), Of(FamilyQuint, ModeInOut)
	InExpo, OutExpo, InOutExpo          = Of(FamilyExpo, ModeIn), Of(FamilyExpo, ModeOut), Of(FamilyExpo, ModeInOut)
	InCirc, OutCirc, InOutCirc          = Of(FamilyCirc, ModeIn), Of(FamilyCirc, ModeOut), Of(FamilyCirc, ModeInOut)
	InBack, OutBack, InOutBack          = Of(FamilyBack, ModeIn), Of(FamilyBack, ModeOut), Of(FamilyBack, ModeInOut)
	InElastic, OutElastic, InOutElastic = Of(FamilyElastic, ModeIn), Of(FamilyElastic, ModeOut), Of(FamilyElastic, ModeInOut)
	InBounce, OutBounce, InOutBounce    = Of(FamilyBounce, ModeIn), Of(FamilyBounce, ModeOut), Of(FamilyBounce, ModeInOut)
)

func bezierUnchecked(x1, y1, x2, y2 float64) Easing {
	return Easing{kind: easeBezier, x1: x1, y1: y1, x2: x2, y2: y2}
}

// Of returns the named curve of a family and mode.
func Of(f EasingFamily, m EasingMode) Easing {
	return Easing{kind: easeNamed, family: f, mode: m}
}

// CubicBezier returns cubic-bezier(x1, y1, x2, y2). The x values must lie in
// 0..1; otherwise it returns [ErrInvalidArgument].
func CubicBezier(x1, y1, x2, y2 float64) (Easing, error) {
	for _, v := range []float64{x1, y1, x2, y2} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return Linear, argErr("cubic-bezier has a non-finite value")
		}
	}
	if x1 < 0 || x1 > 1 || x2 < 0 || x2 > 1 {
		return Linear, argErr("cubic-bezier x values %g and %g must lie in 0..1", x1, x2)
	}
	return bezierUnchecked(x1, y1, x2, y2), nil
}

// Steps returns steps(count, jump). Count must be 1 to [MaxEasingSteps]
// (2 or more for [JumpNone]); otherwise it returns [ErrInvalidArgument].
func Steps(count int, jump StepJump) (Easing, error) {
	if count < 1 || count > MaxEasingSteps {
		return Linear, argErr("steps count %d must be 1 to %d", count, MaxEasingSteps)
	}
	if jump == JumpNone && count < 2 {
		return Linear, argErr("steps(%d, jump-none) needs at least 2 steps", count)
	}
	if jump > JumpBoth {
		return Linear, argErr("unknown step jump %d", jump)
	}
	return Easing{kind: easeSteps, steps: count, jump: jump}, nil
}

// ParseEasing parses CSS easing text: linear, ease, ease-in, ease-out,
// ease-in-out, step-start, step-end, cubic-bezier(a, b, c, d),
// steps(n[, jump]) with start, end, jump-start, jump-end, jump-none or
// jump-both, and the named curves "in-sine", "out-cubic", "in-out-back",
// and so on. Keywords ignore case and surrounding space.
func ParseEasing(text string) (Easing, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	switch s {
	case "linear":
		return Linear, nil
	case "ease":
		return Ease, nil
	case "ease-in":
		return EaseIn, nil
	case "ease-out":
		return EaseOut, nil
	case "ease-in-out":
		return EaseInOut, nil
	case "step-start":
		return StepStart, nil
	case "step-end":
		return StepEnd, nil
	}
	if args, ok := funcArgs(s, "cubic-bezier"); ok {
		if len(args) != 4 {
			return Linear, argErr("easing %q: cubic-bezier takes 4 numbers", text)
		}
		var v [4]float64
		for i, a := range args {
			f, err := strconv.ParseFloat(strings.TrimSpace(a), 64)
			if err != nil {
				return Linear, argErr("easing %q: bad number %q", text, a)
			}
			v[i] = f
		}
		e, err := CubicBezier(v[0], v[1], v[2], v[3])
		if err != nil {
			return Linear, fmt.Errorf("easing %q: %w", text, err)
		}
		return e, nil
	}
	if args, ok := funcArgs(s, "steps"); ok {
		if len(args) < 1 || len(args) > 2 {
			return Linear, argErr("easing %q: steps takes a count and an optional jump", text)
		}
		n, err := strconv.Atoi(strings.TrimSpace(args[0]))
		if err != nil {
			return Linear, argErr("easing %q: bad step count", text)
		}
		jump := JumpEnd
		if len(args) == 2 {
			switch strings.TrimSpace(args[1]) {
			case "start", "jump-start":
				jump = JumpStart
			case "end", "jump-end":
				jump = JumpEnd
			case "jump-none":
				jump = JumpNone
			case "jump-both":
				jump = JumpBoth
			default:
				return Linear, argErr("easing %q: unknown jump %q", text, strings.TrimSpace(args[1]))
			}
		}
		e, err := Steps(n, jump)
		if err != nil {
			return Linear, fmt.Errorf("easing %q: %w", text, err)
		}
		return e, nil
	}
	for _, m := range []struct {
		prefix string
		mode   EasingMode
	}{{"in-out-", ModeInOut}, {"in-", ModeIn}, {"out-", ModeOut}} {
		if rest, ok := strings.CutPrefix(s, m.prefix); ok {
			if i, ok := enumParse(familyNames, rest); ok {
				return Of(EasingFamily(i), m.mode), nil
			}
		}
	}
	return Linear, argErr("easing %q is not a known curve", text)
}

// TryParseEasing is ParseEasing without the error.
func TryParseEasing(text string) (Easing, bool) {
	e, err := ParseEasing(text)
	return e, err == nil
}

// funcArgs splits "name(a, b)" into its arguments.
func funcArgs(s, name string) ([]string, bool) {
	rest, ok := strings.CutPrefix(s, name)
	if !ok {
		return nil, false
	}
	rest = strings.TrimSpace(rest)
	if len(rest) < 2 || rest[0] != '(' || rest[len(rest)-1] != ')' {
		return []string{"?"}, true // malformed: reported by the caller as a bad argument
	}
	inner := strings.TrimSpace(rest[1 : len(rest)-1])
	if inner == "" {
		return nil, true
	}
	return strings.Split(inner, ","), true
}

// String returns CSS easing text that [ParseEasing] reads back to an equal
// Easing: a keyword where one exists, otherwise cubic-bezier(...), steps(...)
// or the named form such as "in-out-cubic".
func (e Easing) String() string {
	switch e.kind {
	case easeBezier:
		switch e {
		case Ease:
			return "ease"
		case EaseIn:
			return "ease-in"
		case EaseOut:
			return "ease-out"
		case EaseInOut:
			return "ease-in-out"
		}
		return fmt.Sprintf("cubic-bezier(%s, %s, %s, %s)", fmtG(e.x1), fmtG(e.y1), fmtG(e.x2), fmtG(e.y2))
	case easeSteps:
		return fmt.Sprintf("steps(%d, jump-%s)", e.steps, strings.ToLower(e.jump.String()))
	case easeNamed:
		return cssName(e.mode.String()) + "-" + strings.ToLower(e.family.String())
	}
	return "linear"
}

func fmtG(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// Evaluate returns the eased progress for linear progress t.
func (e Easing) Evaluate(t float64) float64 {
	switch e.kind {
	case easeBezier:
		return bezierAt(e.x1, e.y1, e.x2, e.y2, t)
	case easeSteps:
		return stepsAt(e.steps, e.jump, t)
	case easeNamed:
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		return namedAt(e.family, e.mode, t)
	}
	return t
}

func bezierAt(x1, y1, x2, y2, x float64) float64 {
	if x < 0 {
		if x1 > 0 {
			return x * y1 / x1
		}
		if y1 == 0 && x2 > 0 {
			return x * y2 / x2
		}
		return 0
	}
	if x > 1 {
		if x2 < 1 {
			return 1 + (x-1)*(y2-1)/(x2-1)
		}
		if x2 == 1 && x1 < 1 {
			return 1 + (x-1)*(y1-1)/(x1-1)
		}
		return 1
	}
	bx := func(s float64) float64 { return 3*(1-s)*(1-s)*s*x1 + 3*(1-s)*s*s*x2 + s*s*s }
	by := func(s float64) float64 { return 3*(1-s)*(1-s)*s*y1 + 3*(1-s)*s*s*y2 + s*s*s }
	// bx is monotonic for x1, x2 in 0..1, so bisection finds the parameter.
	lo, hi := 0.0, 1.0
	for range 60 {
		mid := (lo + hi) / 2
		if bx(mid) < x {
			lo = mid
		} else {
			hi = mid
		}
	}
	return by((lo + hi) / 2)
}

func stepsAt(n int, jump StepJump, t float64) float64 {
	cur := math.Floor(t * float64(n))
	if jump == JumpStart || jump == JumpBoth {
		cur++
	}
	if t >= 0 && cur < 0 {
		cur = 0
	}
	count := float64(n)
	if jump == JumpBoth {
		count++
	}
	if jump == JumpNone {
		count--
	}
	if t <= 1 && cur > count {
		cur = count
	}
	return cur / count
}

const (
	backC1 = 1.70158
	backC2 = backC1 * 1.525
	backC3 = backC1 + 1
	elasC4 = 2 * math.Pi / 3
	elasC5 = 2 * math.Pi / 4.5
)

func bounceOut(t float64) float64 {
	const n1, d1 = 7.5625, 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		t -= 1.5 / d1
		return n1*t*t + 0.75
	case t < 2.5/d1:
		t -= 2.25 / d1
		return n1*t*t + 0.9375
	}
	t -= 2.625 / d1
	return n1*t*t + 0.984375
}

func namedAt(f EasingFamily, m EasingMode, t float64) float64 {
	in, out, inOut := namedParts(f)
	switch m {
	case ModeIn:
		return in(t)
	case ModeOut:
		return out(t)
	}
	return inOut(t)
}

type curveFn func(float64) float64

func polyFamily(p float64) (curveFn, curveFn, curveFn) {
	return func(t float64) float64 { return math.Pow(t, p) },
		func(t float64) float64 { return 1 - math.Pow(1-t, p) },
		func(t float64) float64 {
			if t < 0.5 {
				return math.Pow(2, p-1) * math.Pow(t, p)
			}
			return 1 - math.Pow(-2*t+2, p)/2
		}
}

func namedParts(f EasingFamily) (curveFn, curveFn, curveFn) {
	switch f {
	case FamilySine:
		return func(t float64) float64 { return 1 - math.Cos(t*math.Pi/2) },
			func(t float64) float64 { return math.Sin(t * math.Pi / 2) },
			func(t float64) float64 { return -(math.Cos(math.Pi*t) - 1) / 2 }
	case FamilyQuad:
		return polyFamily(2)
	case FamilyCubic:
		return polyFamily(3)
	case FamilyQuart:
		return polyFamily(4)
	case FamilyQuint:
		return polyFamily(5)
	case FamilyExpo:
		return func(t float64) float64 {
				if t == 0 {
					return 0
				}
				return math.Pow(2, 10*t-10)
			}, func(t float64) float64 {
				if t == 1 {
					return 1
				}
				return 1 - math.Pow(2, -10*t)
			}, func(t float64) float64 {
				switch {
				case t == 0:
					return 0
				case t == 1:
					return 1
				case t < 0.5:
					return math.Pow(2, 20*t-10) / 2
				}
				return (2 - math.Pow(2, -20*t+10)) / 2
			}
	case FamilyCirc:
		return func(t float64) float64 { return 1 - math.Sqrt(1-t*t) },
			func(t float64) float64 { return math.Sqrt(1 - (t-1)*(t-1)) },
			func(t float64) float64 {
				if t < 0.5 {
					return (1 - math.Sqrt(1-(2*t)*(2*t))) / 2
				}
				return (math.Sqrt(1-(-2*t+2)*(-2*t+2)) + 1) / 2
			}
	case FamilyBack:
		return func(t float64) float64 { return backC3*t*t*t - backC1*t*t },
			func(t float64) float64 { return 1 + backC3*math.Pow(t-1, 3) + backC1*math.Pow(t-1, 2) },
			func(t float64) float64 {
				if t < 0.5 {
					return (math.Pow(2*t, 2) * ((backC2+1)*2*t - backC2)) / 2
				}
				return (math.Pow(2*t-2, 2)*((backC2+1)*(2*t-2)+backC2) + 2) / 2
			}
	case FamilyElastic:
		return func(t float64) float64 {
				if t == 0 || t == 1 {
					return t
				}
				return -math.Pow(2, 10*t-10) * math.Sin((10*t-10.75)*elasC4)
			}, func(t float64) float64 {
				if t == 0 || t == 1 {
					return t
				}
				return math.Pow(2, -10*t)*math.Sin((10*t-0.75)*elasC4) + 1
			}, func(t float64) float64 {
				if t == 0 || t == 1 {
					return t
				}
				if t < 0.5 {
					return -(math.Pow(2, 20*t-10) * math.Sin((20*t-11.125)*elasC5)) / 2
				}
				return math.Pow(2, -20*t+10)*math.Sin((20*t-11.125)*elasC5)/2 + 1
			}
	}
	// Bounce.
	return func(t float64) float64 { return 1 - bounceOut(1-t) },
		bounceOut,
		func(t float64) float64 {
			if t < 0.5 {
				return (1 - bounceOut(1-2*t)) / 2
			}
			return (1 + bounceOut(2*t-1)) / 2
		}
}

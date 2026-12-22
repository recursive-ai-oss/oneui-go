package cssvalue

import "strings"

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// lengthUnits are the units of <length> (CSS Values 4 section 6, CSS
// Conditional 5 section 4.1), with the small, large and dynamic viewport units.
var lengthUnits = words("px em rem ex rex cap rcap ch rch ic ric lh rlh vw vh vi vb vmin vmax " +
	"svw svh svi svb svmin svmax lvw lvh lvi lvb lvmin lvmax dvw dvh dvi dvb dvmin dvmax " +
	"cqw cqh cqi cqb cqmin cqmax cm mm q in pt pc")

var dimensionUnits = map[string]map[string]bool{
	"length":     lengthUnits,
	"angle":      words("deg grad rad turn"),
	"time":       words("s ms"),
	"resolution": words("dpi dpcm dppx x"),
	"frequency":  words("hz khz"),
	"flex":       words("fr"),
}

// LengthUnit reports whether unit, in lower case, is a unit of <length>.
func LengthUnit(unit string) bool { return lengthUnits[unit] }

// mathFunctions give a numeric value whose type is known only once evaluated.
var mathFunctions = words("calc min max clamp round mod rem sin cos tan asin acos atan atan2 pow sqrt hypot log exp abs sign " +
	"progress sibling-index sibling-count calc-size -webkit-calc -moz-calc anchor anchor-size")

// substitutions can stand for anything, so a value holding one is not checked.
var substitutions = words("var env attr if toggle inherit first-valid random random-item ident")

var colorFunctions = words("rgb rgba hsl hsla hwb lab lch oklab oklch color color-mix color-contrast contrast-color " +
	"light-dark device-cmyk ictcp jzazbz jzczhz alpha dynamic-range-limit-mix")

var imageFunctions = words("linear-gradient radial-gradient conic-gradient repeating-linear-gradient repeating-radial-gradient " +
	"repeating-conic-gradient image image-set cross-fade element paint light-dark -webkit-gradient -webkit-linear-gradient " +
	"-webkit-radial-gradient -webkit-repeating-linear-gradient -webkit-repeating-radial-gradient -webkit-image-set " +
	"-webkit-cross-fade -moz-linear-gradient -moz-radial-gradient")

// colorNames are the named and system colors (CSS Color 4 sections 6 and 10).
var colorNames = words("transparent currentcolor aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond " +
	"blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue " +
	"darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred " +
	"darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray " +
	"dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow " +
	"grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral " +
	"lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue " +
	"lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue " +
	"mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue " +
	"mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen " +
	"paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue " +
	"saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen " +
	"steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen " +
	"accentcolor accentcolortext activetext buttonborder buttonface buttontext canvas canvastext field fieldtext graytext " +
	"highlight highlighttext linktext mark marktext selecteditem selecteditemtext visitedtext activeborder activecaption " +
	"appworkspace background buttonhighlight buttonshadow captiontext inactiveborder inactivecaption inactivecaptiontext " +
	"infobackground infotext menu menutext scrollbar threeddarkshadow threedface threedhighlight threedlightshadow threedshadow " +
	"window windowframe windowtext")

var cssWide = words("inherit initial unset revert revert-layer revert-rule")

// typ matches a <type>.
func (m *matcher) typ(n *node, from []int) []int {
	var out []int
	leaf := func(ok func(t *token) bool) []int {
		for _, p := range from {
			if p >= len(m.toks) {
				continue
			}
			t := &m.toks[p]
			if t.kind == tFunction && mathFunctions[t.text] || ok(t) {
				out = union(out, []int{p + 1})
			} else {
				m.miss(p, "")
			}
		}
		return out
	}
	inRange := func(t *token) bool {
		// Only a literal is checked against the range.
		lo := n.lo
		if lo == "" {
			lo = m.lo
		}
		return !(lo == "0" && t.num < 0 || lo == "1" && t.num < 1)
	}
	dim := func(t *token, units map[string]bool) bool { return t.kind == tDimension && units[t.unit] && inRange(t) }
	switch n.word {
	case "length":
		return leaf(func(t *token) bool { return dim(t, lengthUnits) || t.kind == tNumber && t.num == 0 })
	case "angle":
		return leaf(func(t *token) bool { return dim(t, dimensionUnits["angle"]) || t.kind == tNumber && t.num == 0 })
	case "time", "resolution", "frequency", "flex":
		return leaf(func(t *token) bool { return dim(t, dimensionUnits[n.word]) })
	case "percentage":
		return leaf(func(t *token) bool { return t.kind == tPercentage && inRange(t) })
	case "number":
		return leaf(func(t *token) bool { return t.kind == tNumber && inRange(t) })
	case "integer":
		return leaf(func(t *token) bool {
			return t.kind == tNumber && !strings.ContainsAny(t.text, ".eE") && inRange(t)
		})
	case "zero":
		return leaf(func(t *token) bool { return t.kind == tNumber && t.num == 0 })
	case "string":
		return leaf(func(t *token) bool { return t.kind == tString })
	case "url":
		return leaf(func(t *token) bool {
			return t.kind == tURL || t.kind == tFunction && (t.text == "url" || t.text == "src")
		})
	case "custom-ident":
		return leaf(func(t *token) bool { return t.kind == tIdent && !cssWide[strings.ToLower(t.text)] })
	case "ident":
		return leaf(func(t *token) bool { return t.kind == tIdent })
	case "dashed-ident", "custom-property-name":
		return leaf(func(t *token) bool { return t.kind == tIdent && strings.HasPrefix(t.text, "--") })
	case "hex-color":
		return leaf(hexColor)
	case "color", "color-base":
		return leaf(func(t *token) bool {
			return hexColor(t) || t.kind == tIdent && colorNames[strings.ToLower(t.text)] || t.kind == tFunction && colorFunctions[t.text]
		})
	case "image", "gradient":
		return leaf(func(t *token) bool {
			return t.kind == tURL || t.kind == tFunction && (t.text == "url" || imageFunctions[t.text])
		})
	case "declaration-value", "any-value":
		for _, p := range from {
			for q := p + 1; q <= len(m.toks); q++ {
				out = union(out, []int{q})
			}
		}
		return out
	}
	d, ok := typeSyntax[n.word]
	if o, more := typeOverrides[n.word]; more {
		d, ok = o, true
	}
	if ok {
		if g := definition("<"+n.word, d); g != nil {
			saved := m.lo
			if n.lo != "" {
				m.lo = n.lo
			}
			out = m.ends(g, from)
			m.lo = saved
			return out
		}
	}
	if name, ok := strings.CutSuffix(n.word, "()"); ok {
		name = strings.ToLower(name)
		if d, known := functionSyntax[name]; known && !mathFunctions[name] {
			if g := definition("("+name, d); g != nil {
				return m.ends(g, from)
			}
		}
		for _, p := range from {
			if p < len(m.toks) && m.toks[p].kind == tFunction && m.toks[p].text == name {
				out = union(out, []int{p + 1})
			}
		}
		return out
	}
	// A type with no definition takes one component value, so a gap here never
	// rejects a valid declaration.
	return m.anyOne(from)
}

func hexColor(t *token) bool {
	if t.kind != tHash {
		return false
	}
	h := t.text[1:]
	switch len(h) {
	case 3, 4, 6, 8:
	default:
		return false
	}
	return strings.Trim(h, "0123456789abcdefABCDEF") == ""
}

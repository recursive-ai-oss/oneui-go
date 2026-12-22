package template

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneui/internal/cssvalue"
)

// CheckValue matches the value of a declaration against the property's value
// definition in the CSS specifications and returns "OUI0102" with a message for
// one that does not match, or "". It is stricter than [CheckDecl], which only
// checks the keywords of keyword-valued properties; the generator reports what
// CheckValue alone finds as a warning, or as an error in strict mode.
//
// Custom properties, unknown properties, values with var(), env() or another
// substitution function, vendor keywords and the arguments of math and color
// functions are not checked.
func CheckValue(name, value string) (id, msg string) {
	lname := strings.ToLower(name)
	if _, ok := cssProperties[lname]; !ok {
		return "", ""
	}
	r, ok := cssvalue.Check(lname, value)
	if ok {
		return "", ""
	}
	switch {
	case r.Reason != "":
		msg = r.Reason + " " + r.Token + " in " + name
	case r.Token != "":
		msg = "\"" + r.Token + "\" does not fit " + name
	default:
		msg = "the value of " + name + " is incomplete"
	}
	msg += "; " + name + " takes " + r.Definition
	if len(msg) > 400 {
		msg = msg[:strings.LastIndexByte(msg[:400], ' ')] + " ..."
	}
	if r.Reason == "" {
		if c := nearest(strings.ToLower(r.Token), r.Keywords); c != "" {
			msg += "; did you mean " + strconv.Quote(c) + "?"
		}
	}
	return "OUI0102", msg
}

// nearest returns the word of list closest in spelling to s, or "".
func nearest(s string, list []string) string {
	if s == "" || len(s) > 64 {
		return ""
	}
	best, bestD := "", max(1, len(s)/3)+1
	for _, w := range list {
		if d := editDistance(s, w); d > 0 && d < bestD {
			best, bestD = w, d
		}
	}
	return best
}

// dimension splits a number with an optional unit.
func dimension(s string) (n float64, unit string, ok bool) {
	i := len(s)
	for i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z' || s[i-1] == '%') {
		i--
	}
	n, err := strconv.ParseFloat(s[:i], 64)
	return n, s[i:], err == nil
}

func lengthUnit(u string) bool { return cssvalue.LengthUnit(u) }

func mathFunction(v string) bool {
	name, _, ok := strings.Cut(v, "(")
	switch name {
	case "calc", "min", "max", "clamp", "round", "mod", "rem", "abs", "sign", "pow", "sqrt", "hypot", "log", "exp":
		return ok
	}
	return false
}

// substituted reports whether v holds a function that stands for a value known
// only at run time.
func substituted(v string) bool {
	return strings.Contains(v, "var(") || strings.Contains(v, "env(")
}

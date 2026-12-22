package compiler

import (
	"fmt"
	"strings"

	"recursiveai.org/go/oneui/template"
)

// The keywords of the <iframe> attributes (HTML Standard, "the iframe element";
// Referrer Policy section 3).
var (
	referrerPolicies = words("no-referrer no-referrer-when-downgrade same-origin origin strict-origin " +
		"origin-when-cross-origin strict-origin-when-cross-origin unsafe-url")
	sandboxKeywords = words("allow-downloads allow-forms allow-modals allow-orientation-lock allow-pointer-lock " +
		"allow-popups allow-popups-to-escape-sandbox allow-presentation allow-same-origin allow-scripts " +
		"allow-top-navigation allow-top-navigation-by-user-activation allow-top-navigation-to-custom-protocols")
)

// fixedValues checks the attribute values written out in full: a canvas size
// (OUI0086) and the keywords and sizes of an iframe (OUI0090).
func (k *checker) fixedValues(el *template.Element) {
	if el.Tag != "canvas" && el.Tag != "iframe" {
		return
	}
	for i := range el.Attrs {
		a := &el.Attrs[i]
		value, fixed := fixedText(a)
		if !fixed {
			continue
		}
		switch {
		case el.Tag == "canvas" && (a.Name == "width" || a.Name == "height"):
			if !digits(strings.Trim(value, " \t\r\n\f")) {
				// The browser would use the default size.
				k.newDiag("OUI0086", a.Pos, "<canvas> %s must be a whole number, such as %s=\"320\", or bound: %s=\"{W}\"", a.Name, a.Name, a.Name)
			}
		case el.Tag == "iframe":
			if want := iframeProblem(a.Name, value); want != "" {
				k.diagPos("OUI0090", a.Pos, "<iframe> %s is %s", a.Name, want)
			}
		}
	}
}

// iframeProblem returns what the attribute takes when value is not it.
func iframeProblem(name, value string) string {
	v := strings.ToLower(value)
	switch name {
	case "loading":
		if v != "eager" && v != "lazy" {
			return "eager or lazy"
		}
	case "referrerpolicy":
		if v != "" && !referrerPolicies[v] {
			return "a referrer policy, such as no-referrer or strict-origin-when-cross-origin"
		}
	case "sandbox":
		for _, f := range strings.Fields(v) {
			if !sandboxKeywords[f] {
				return fmt.Sprintf("a list of sandbox keywords, such as allow-scripts allow-forms; %q is not one", f)
			}
		}
	case "width", "height":
		if !digits(strings.TrimSuffix(v, "%")) {
			return "a whole number of pixels or a percentage"
		}
	}
	return ""
}

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// fixedText returns the value of an attribute that has one and no {expression}.
func fixedText(a *template.Attr) (string, bool) {
	if !a.HasValue {
		return "", false
	}
	var b strings.Builder
	for _, p := range a.Value {
		if p.Expr != nil {
			return "", false
		}
		b.WriteString(p.Lit)
	}
	return b.String(), true
}

// newDiag reports a warning that strict mode makes an error.
func (k *checker) newDiag(id string, pos template.Pos, format string, args ...any) {
	before := len(k.g.diags)
	k.diagPos(id, pos, format, args...)
	k.g.markNew(before)
}

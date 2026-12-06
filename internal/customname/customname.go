// Package customname checks custom element names against the HTML Standard.
package customname

import "strings"

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// reserved are the hyphenated names HTML gives to SVG and MathML
// elements, so they cannot be custom elements.
var reserved = set("annotation-xml color-profile font-face font-face-src font-face-uri font-face-format font-face-name missing-glyph")

// Valid reports whether name matches the HTML Standard's
// "valid custom element name": a lower-case ASCII letter first, a hyphen
// somewhere, no ASCII upper-case letter, only PCENChar characters, and not one
// of the reserved names.
func Valid(name string) bool {
	if reserved[name] || !strings.Contains(name, "-") {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case i == 0:
			return false
		case r == '-' || r == '.' || r == '_' || r >= '0' && r <= '9' || r == 0xB7,
			r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6, r >= 0xF8 && r <= 0x37D,
			r >= 0x37F && r <= 0x1FFF, r == 0x200C, r == 0x200D, r == 0x203F, r == 0x2040,
			r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF, r >= 0x3001 && r <= 0xD7FF,
			r >= 0xF900 && r <= 0xFDCF, r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000 && r <= 0xEFFFF:
		default:
			return false
		}
	}
	return true
}

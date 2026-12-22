package template

import (
	"strings"
	"testing"
)

func TestParseCSSErrors(t *testing.T) {
	for _, tc := range []struct {
		css, id string
		line    int
		col     int
	}{
		{".a { color red; }", "OUI0100", 1, 6},
		{".a { color: red;", "OUI0100", 1, 4},
		{"@import url(x.css);\n.a { color: red; }", "OUI0103", 1, 1},
		{".a:bogus { color: red; }", "OUI0103", 1, 3},
		{".a { color: red; @page { x: y } }", "OUI0103", 1, 18},
		{".a::before { .b { color: blue; } }", "OUI0103", 1, 14},
		{"@scope (.a) { p { color: red; } }", "OUI0103", 1, 1},
		{".a::scroll-button(sideways) { color: red }", "OUI0103", 1, 3},
		{"@container (min-widht: 1px) { .a { color: red; } }", "OUI0105", 1, 1},
		{"@property x { syntax: \"*\"; inherits: false; }", "OUI0106", 1, 1},
		{"@page { margin: 1cm; }", "OUI0103", 1, 1},
		{".a::nope { color: red }", "OUI0103", 1, 3},
	} {
		_, err := ParseCSS(tc.css)
		errs := Errors(err)
		if len(errs) != 1 || errs[0].ID != tc.id || errs[0].Line != tc.line || errs[0].Col != tc.col {
			t.Errorf("%q: got %v, want %s at %d:%d", tc.css, errs, tc.id, tc.line, tc.col)
		}
	}
}

func TestParseCSSAccepts(t *testing.T) {
	for _, css := range []string{
		"", "/* c */ .a { color : red ; }", ".a { color: red !important }",
		"@media (min-width: 600px) { .a { color: red; } }", "@keyframes s { from { opacity: 0; } to { opacity: 1; } }",
		"@font-face { font-family: X; src: url(x.woff2); }", "@layer base { .a { color: red } }", "@layer a, b;",
		".a:hover > p::before, #x[title^=\"a\"] { content: \"}\"; }", ":global(body) { margin: 0 } .a :global(.b) { color: red }",
		".a:nth-child(2n+1):not(.b) { --x: 1 }", ".a { background: url(data:image/png;base64,AAAA) }",
	} {
		if _, errs := ParseCSS(css); errs != nil {
			t.Errorf("%q: %v", css, errs)
		}
	}
}

func TestCheckDecl(t *testing.T) {
	for _, tc := range []struct{ name, value, id string }{
		{"color", "red", ""}, {"colr", "red", "OUI0101"}, {"-webkit-foo", "1", "OUI0101"}, {"--x", "anything", ""},
		{"flex-direction", "column", ""}, {"flex-direction", "zzbad", "OUI0102"}, {"flex-direction", "10px", "OUI0102"},
		{"flex-direction", "var(--d)", ""}, {"flex-direction", "inherit", ""}, {"line-height", "1.5", ""},
		{"line-height", "bogus", "OUI0102"}, {"z-index", "10", ""}, {"width", "", "OUI0102"}, {"width", "calc(1px", "OUI0102"},
		{"cursor", "pointer", ""},
		{"font-variant-numeric", "tabular-nums", ""}, {"font-variant-numeric", "normal", ""}, {"font-variant-numeric", "oldstyle-nums diagonal-fractions slashed-zero", ""},
		{"font-variant-numeric", "tabular", "OUI0102"}, {"font-variant-numeric", "var(--n)", ""},
	} {
		if id, _ := CheckDecl(tc.name, tc.value); id != tc.id {
			t.Errorf("%s: %s: got %q, want %q", tc.name, tc.value, id, tc.id)
		}
	}
	if _, msg := CheckDecl("colr", "red"); !strings.Contains(msg, "color") {
		t.Errorf("no suggestion in %q", msg)
	}
}

func TestScopeSheet(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{".a { color: red }", ".a[s] { color: red }"},
		{".a > p:first-child, b { x: y }", ".a > p:first-child[s], b[s] { x: y }"},
		{".a::before { x: y }", ".a[s]::before { x: y }"},
		{".a:before { x: y }", ".a[s]:before { x: y }"},
		{":global(body) { m: 0 } .a :global(.b) { c: r }", "body { m: 0 } .a .b { c: r }"},
		{".a:not(.b > c) { x: y }", ".a:not(.b > c)[s] { x: y }"},
		{"@media (min-width: 1px) { p { x: y } }", "@media (min-width: 1px) { p[s] { x: y } }"},
		{"@keyframes k { from { x: y } }", "@keyframes k { from { x: y } }"},
		{":root { --x: 1 }", ":root { --x: 1 }"},
		{"div p[title~=\"a b\"] { x: y }", "div p[title~=\"a b\"][s] { x: y }"},
	} {
		sh, errs := ParseCSS(tc.in)
		if errs != nil {
			t.Fatalf("%q: %v", tc.in, errs)
		}
		if got := ScopeSheet(tc.in, sh, "s"); got != tc.want {
			t.Errorf("%q:\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func FuzzParseCSS(f *testing.F) {
	for _, s := range []string{".a { color: red }", "@media x { .a { b: c } }", ":global(a) b::before { c: d }", "{", "}", ".a {", "@", "/*", "\"", ".a { b: url(", "@keyframes k { from { a: b } }",
		".a { .b & { c: d } @media x { e: f } }", "p::before { &:hover { c: d } }", "@container card (1px < width) and style(--a: 1) { p { c: d } }",
		"@property --x { syntax: \"<length>\"; inherits: true }"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		sh, err := ParseCSS(s)
		errs := Errors(err)
		for _, e := range errs {
			if e.Line < 1 || e.Col < 1 {
				t.Fatalf("bad position %d:%d for %q", e.Line, e.Col, s)
			}
		}
		_ = ScopeSheet(s, sh, "a")
		Lint(s, sh)
		for _, r := range sh.Rules {
			for _, d := range r.Decls {
				CheckValue(d.Name, d.Value)
			}
		}
		_, _ = ParseInline(s)
	})
}

package template

import (
	"strings"
	"testing"
)

func TestNesting(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{".card { .title { &:hover { c: d } } }", ".card .title:hover[s] { c: d; }"},
		{".a { c: d; > .b { e: f } g: h }", ".a[s] { c: d; }\n.a > .b[s] { e: f; }\n.a[s] { g: h; }"},
		{".a { .x & { c: d !important } }", ".x :is(.a)[s] { c: d !important; }"},
		{".a, .b { &.on { c: d } p { e: f } }", ":is(.a, .b).on[s] { c: d; }\n:is(.a, .b) p[s] { e: f; }"},
		{".a { c: d; @media (min-width: 1px) { e: f; b { g: h } } }", ".a[s] { c: d; }\n@media (min-width: 1px) {\n.a[s] { e: f; }\n.a b[s] { g: h; }\n}"},
		{".a::before { &:hover { c: d } }", ".a[s]::before:hover { c: d; }"},
		{":global(.dark) { .a { c: d } }", ".dark .a[s] { c: d; }"},
		{".a { --x: { y }; }", ".a[s] { --x: { y }; }"},
		{"@container (min-width: 1px) { p { c: d } }", "@container (min-width: 1px) { p[s] { c: d } }"},
		{".a::scroll-button(up):disabled { c: d }", ".a[s]::scroll-button(up):disabled { c: d }"},
	} {
		sheet, err := ParseCSS(tc.in)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if errs := Lint(tc.in, sheet); len(errs) > 0 {
			t.Errorf("%q: lint %v", tc.in, errs)
		}
		if got := ScopeSheet(tc.in, sheet, "s"); got != tc.want {
			t.Errorf("%q:\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestNestingIsBounded(t *testing.T) {
	// Every level repeats its parent's selector list several times.
	src := ".a, .b { " + strings.Repeat("& & & & { ", 40) + "c: d" + strings.Repeat(" }", 41)
	_, err := ParseCSS(src)
	if errs := Errors(err); len(errs) != 1 || errs[0].ID != "OUI0100" {
		t.Fatalf("got %v", err)
	}
	deep := strings.Repeat("a { ", MaxDepth+10) + strings.Repeat("}", MaxDepth+10)
	if _, err := ParseCSS(deep); err == nil {
		t.Fatal("deep nesting was accepted")
	}
}

func TestContainerAndDescriptorRules(t *testing.T) {
	for css, id := range map[string]string{
		"@container card (400px <= width < 800px) and (orientation: portrait) { p { c: d } }": "",
		"@container not (min-width: 1px) { p { c: d } }":                                      "",
		"@container ((width > 1em) or (height > 1em)) and style(--a: 1) { p { c: d } }":       "",
		"@container (min-aspect-ratio: 16/9), (width: calc(1px + 1em)) { p { c: d } }":        "",
		"@container { p { c: d } }":                                                   "OUI0105",
		"@container card { p { c: d } }":                                              "OUI0105",
		"@container (min-width: banana) { p { c: d } }":                               "OUI0105",
		"@container (width > 1px) and (height > 1px) or (width < 5px) { p { c: d } }": "OUI0105",
		"@property --x { syntax: \"<length>\"; inherits: true; initial-value: 0px; }": "",
		"@property --x { syntax: \"<length>\"; inherits: false; }":                    "OUI0106",
		"@counter-style thumbs { system: cyclic; symbols: \"a\"; }":                   "",
		"@counter-style none { system: cyclic; }":                                     "OUI0106",
	} {
		_, err := ParseCSS(css)
		got := ""
		if errs := Errors(err); len(errs) > 0 {
			got = errs[0].ID
		}
		if got != id {
			t.Errorf("%q: got %v, want %q", css, err, id)
		}
	}
}

func TestCheckValue(t *testing.T) {
	ok := []string{
		"position: sticky", "width: 10px", "width: fit-content", "width: calc(100% - 2px)", "width: var(--w)",
		"margin: 0 auto -4px", "color: #abc", "color: rgb(0 0 0 / 50%)", "color: oklch(0.7 0.1 200)", "display: -webkit-box",
		"display: inline-flex", "cursor: url(a.png) 2 2, pointer", "cursor: hand", "cursor: -webkit-grab", "app-region: no-drag",
		"font: italic bold 12px/1.5 \"Segoe UI\", sans-serif", "font-family: Arial, Helvetica, sans-serif",
		"background: url(a.png) no-repeat center / cover, linear-gradient(to right, red, blue 50%)",
		"box-shadow: 0 1px 2px rgba(0,0,0,.1), inset 0 0 0 1px currentColor", "border: 1px solid transparent",
		"transition: color .15s ease-in-out, background-color 150ms cubic-bezier(0.4, 0, 0.2, 1)",
		"transform: translate(-50%, -50%) rotate(45deg) scale(0.95)", "grid-template-columns: repeat(auto-fill, minmax(200px, 1fr))",
		"grid-template-areas: \"a b\" \"c d\"", "grid-template-columns: [full-start] minmax(1em, 1fr) [full-end]", "clip-path: polygon(0 0, 100% 0, 50% 100%)",
		"background-image: radial-gradient(circle at 50% 50%, red 0%, transparent 70%)", "width: max(10px, min(50%, 20em))",
		"outline: 2px solid color-mix(in srgb, currentColor 50%, transparent)", "animation: fade 200ms ease-out both, spin 1s steps(8, jump-end) infinite", "grid-area: 1 / 2 / 3 / 4", "flex: 1 1 0%", "aspect-ratio: 16 / 9",
		"animation: spin 1s linear infinite", "text-decoration: underline dotted red", "z-index: -1", "opacity: 50%",
		"filter: blur(4px) drop-shadow(0 0 2px black)", "inset: 0", "gap: 8px 1em", "line-height: 1.5", "will-change: transform",
		"stroke-width: 1.5", "fill: currentColor", "border-radius: 50% / 10px", "content: \"x\" attr(data-n)", "scrollbar-color: #000 #fff",
	}
	bad := []string{
		"position: stickyy", "width: banana", "color: #xyz", "display: flexx", "margin: 10pxx", "width: -1px",
		"color: 10px", "margin: 1px 2px 3px 4px 5px", "opacity: red", "z-index: 1.5", "border: 1px solidd red", "width: 10",
	}
	for i, list := range [][]string{ok, bad} {
		for _, decl := range list {
			name, value, _ := strings.Cut(decl, ": ")
			id, msg := CheckValue(name, value)
			if (id != "") != (i == 1) {
				t.Errorf("%s: got %q %s", decl, id, msg)
			}
		}
	}
	if _, msg := CheckValue("position", "stickyy"); !strings.Contains(msg, `did you mean "sticky"?`) {
		t.Errorf("no suggestion in %q", msg)
	}
}

func TestHostileSheetsStayLinear(t *testing.T) {
	long := "." + strings.Repeat("a", 200<<10)
	for _, src := range []string{
		long + " { " + strings.Repeat("x: y; b { c: d } ", 5000) + "}",
		".a { " + strings.Repeat("x: y; & & { c: d } ", 20000) + "}",
		"a" + strings.Repeat(":not(", 100<<10) + strings.Repeat(")", 100<<10) + " { c: d }",
		"@container " + strings.Repeat("(", 100<<10) + " { p { c: d } }",
	} {
		sheet, _ := ParseCSS(src)
		Lint(src, sheet)
		if out := ScopeSheet(src, sheet, "s"); len(out) > len(src)+4*maxNestedTotal {
			t.Errorf("scoping wrote %d bytes of %d", len(out), len(src))
		}
	}
}

package gen_test

import (
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/gen"
)

// TestWarnsWhatUsedToBuild checks that constructs which earlier versions accepted
// still generate, with a warning, and fail only in strict mode.
func TestWarnsWhatUsedToBuild(t *testing.T) {
	for _, tc := range []struct {
		name, html, css string
		ids             string
	}{
		{"css value", `<p></p>`, `p { width: banana; }`, "OUI0102"},
		{"static style value", `<p style="margin: 10pxx"></p>`, "", "OUI0102"},
		{"style directive value", `<p style:color="#xyz"></p>`, "", "OUI0102"},
		{"cursor", `<p></p>`, `p { cursor: pointr; }`, "OUI0102"},
		{"directive line", "@using X\n<p></p>", "", "OUI0085"},
		{"canvas size", `<canvas width="12px" height="{1}"></canvas>`, "", "OUI0086"},
		{"host", `<p></p>`, `:host { color: red; }`, "OUI0103"},
		{"after a pseudo-element", `<p></p>`, `p::before:first-child { color: red; }`, "OUI0103"},
		{"ampersand", `<p></p>`, `& p { color: red; }`, "OUI0103"},
		{"selection padding", `<p></p>`, `p::selection { padding: 1px; }`, "OUI0104"},
		{"nested selection", `<p></p>`, `p::selection { &:hover { margin: 1px; } }`, "OUI0104"},
	} {
		for _, strict := range []bool{false, true} {
			files := map[string]string{"comp.go": baseGo, "Comp.html": tc.html, "Other.html": `<slot name="a" />`}
			if tc.css != "" {
				files["Comp.css"] = tc.css
			}
			res, err := gen.Generate(gen.Input{Files: files, ImportPath: "example.test/p", Strict: strict})
			if err != nil {
				t.Fatal(err)
			}
			list := res.Warnings
			if strict {
				list = res.Diagnostics
			}
			var ids []string
			for _, d := range list {
				ids = append(ids, d.ID)
			}
			if got := strings.Join(slices.Compact(ids), " "); got != tc.ids || res.HasErrors() != strict || (len(res.Files) > 0) == strict {
				t.Errorf("%s (strict %v): got %q, errors %v, warnings %v", tc.name, strict, got, res.Diagnostics, res.Warnings)
			}
		}
	}
}

// TestUnpairedHTMLIsNotATemplate checks that an .html file with no component
// beside it is left alone, in strict mode too, unless StrictTemplates asks.
func TestUnpairedHTMLIsNotATemplate(t *testing.T) {
	files := map[string]string{"comp.go": baseGo, "Comp.html": `<p></p>`, "Other.html": `<slot name="a" />`, "Page.html": `<!DOCTYPE html><p @x>{y`}
	for _, strict := range []bool{false, true} {
		res, err := gen.Generate(gen.Input{Files: files, ImportPath: "example.test/p", Strict: strict})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Diagnostics)+len(res.Warnings) != 0 || res.Files["Comp_oneui.go"] == nil || res.Files["Page_oneui.go"] != nil {
			t.Errorf("strict %v: errors %v, warnings %v", strict, res.Diagnostics, res.Warnings)
		}
	}
	res, err := gen.Generate(gen.Input{Files: files, ImportPath: "example.test/p", StrictTemplates: true})
	if err != nil || len(res.Diagnostics) != 1 || res.Diagnostics[0].ID != "OUI0001" || res.Diagnostics[0].File != "Page.html" {
		t.Errorf("strict templates: %v %v", err, res.Diagnostics)
	}
}

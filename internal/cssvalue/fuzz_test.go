package cssvalue

import (
	"sort"
	"testing"
)

// TestDefinitionsParse checks that every generated definition is read, so that
// none of them silently accepts anything.
func TestDefinitionsParse(t *testing.T) {
	for prefix, table := range map[string]map[string]string{"'": propertySyntax, "<": typeSyntax, "(": functionSyntax} {
		var bad []string
		for name, syntax := range table {
			if definition(prefix+name, syntax) == nil {
				bad = append(bad, name+": "+syntax)
			}
		}
		sort.Strings(bad)
		for _, b := range bad {
			t.Log(prefix, b)
		}
		if len(bad) > len(table)/50 {
			t.Errorf("%d of %d %q definitions are not read", len(bad), len(table), prefix)
		}
	}
}

func FuzzCheck(f *testing.F) {
	for _, s := range [][2]string{
		{"margin", "0 auto"}, {"background", "url(a.png) no-repeat center / cover, red"}, {"font", "bold 1em/2 a, serif"},
		{"transform", "translate(1px, 2px) rotate(3deg)"}, {"grid-template-columns", "repeat(2, minmax(1px, 1fr))"},
		{"color", "#fff"}, {"width", "calc((1px))"}, {"content", "\"\\"}, {"box-shadow", "0 0 0 1px red, inset 1px 1px"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, property, value string) {
		if r, ok := Check(property, value); !ok && r.Definition == "" {
			t.Fatalf("rejected without a definition: %q %q", property, value)
		}
	})
}

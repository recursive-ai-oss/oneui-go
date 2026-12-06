package gen_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui/gen"
)

// A parameter whose type is a struct declared in the component's own package takes a value of that
// same type from a template in another package. The type seen from the library and the type seen
// from the caller are one Go type, so passing it is accepted, and a different struct is refused.
func TestParamTypeIdentityAcrossPackages(t *testing.T) {
	lib := "package kit\n\nimport \"recursiveai.org/go/oneui\"\n\n" +
		"type TabsModel struct{ Value string }\n\ntype Other struct{ Value string }\n\n" +
		"type Tabs struct {\n\toneui.Base\n\tModel TabsModel `oneui:\"param\"`\n\tList []TabsModel `oneui:\"param\"`\n}\n"
	screen := "package app\n\nimport (\n\t\"example.test/app/kit\"\n\t\"recursiveai.org/go/oneui\"\n)\n\n" +
		"type Screen struct{ oneui.Base }\n\n" +
		"func (s *Screen) Model() kit.TabsModel { return kit.TabsModel{} }\n" +
		"func (s *Screen) List() []kit.TabsModel { return nil }\n" +
		"func (s *Screen) Wrong() kit.Other { return kit.Other{} }\n"
	libs := []gen.Library{{Dir: "kit", ImportPath: "example.test/app/kit"}}
	files := func(html string) map[string]string {
		return map[string]string{"app.go": screen, "Screen.html": html, "kit/kit.go": lib, "kit/Tabs.html": `<div>{Model.Value}</div>`}
	}

	res, err := gen.Generate(gen.Input{ImportPath: "example.test/app", Libraries: libs, Files: files(`<Tabs Model="{Model()}" List="{List()}" />`)})
	if err != nil || res.HasErrors() {
		t.Fatalf("%v %v", err, res.Diagnostics)
	}

	res, err = gen.Generate(gen.Input{ImportPath: "example.test/app", Libraries: libs, Files: files(`<Tabs Model="{Wrong()}" />`)})
	if err != nil || len(res.Diagnostics) != 1 || res.Diagnostics[0].ID != "OUI0032" || !strings.Contains(res.Diagnostics[0].Msg, "Other") {
		t.Fatalf("%v %v", err, res.Diagnostics)
	}
}

// The same-package case: a component takes a struct of its own package from a sibling template.
func TestParamTypeIdentitySamePackage(t *testing.T) {
	goSrc := "package app\n\nimport \"recursiveai.org/go/oneui\"\n\ntype Model struct{ Value string }\n\n" +
		"type Tabs struct {\n\toneui.Base\n\tM Model `oneui:\"param\"`\n}\n\ntype Screen struct{ oneui.Base }\n\nfunc (s *Screen) Model() Model { return Model{} }\n"
	res, err := gen.Generate(gen.Input{ImportPath: "example.test/app", Files: map[string]string{"app.go": goSrc,
		"Screen.html": `<Tabs M="{Model()}" />`, "Tabs.html": `<div>{M.Value}</div>`}})
	if err != nil || res.HasErrors() {
		t.Fatalf("%v %v", err, res.Diagnostics)
	}
}

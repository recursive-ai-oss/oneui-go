package gen_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/oneui/gen"
)

// A template that names a field the struct does not have is a diagnostic with
// a position and an identifier, and nothing is generated.
func ExampleGenerate() {
	res, err := gen.Generate(gen.Input{
		ImportPath: "example.test/hello",
		Files: map[string]string{
			"hello.go": `package hello

import "recursiveai.org/go/oneui"

type Hello struct {
	oneui.Base
	Name string ` + "`oneui:\"state\"`" + `
}
`,
			"Hello.html": `<p>Hello {Nme}</p>`,
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, d := range res.Diagnostics {
		fmt.Println(d)
	}
	fmt.Println(errors.Is(res.Err(), gen.ErrDiagnostics), len(res.Files))
	// Output:
	// Hello.html:1:11: OUI0031: Nme is not a field, method, row variable or constant of Hello; declare it on the struct or fix the name
	// true 0
}

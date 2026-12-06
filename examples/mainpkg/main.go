// Command mainpkg is a component declared in package main, the shape of a small app. Under the
// oneui_reload tag its templates can be reloaded like those of any other package.
package main

import (
	"fmt"
	"os"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Hello greets by name.
type Hello struct {
	oneui.Base
	Name string `oneui:"state"`
}

func main() {
	doc := dom.New()
	ctx := oneui.New(doc)
	h := &Hello{Name: "world"}
	if err := ctx.Mount(h); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(doc.HTML())
	if len(os.Args) > 1 && os.Args[1] == "reload" {
		reloadDemo(ctx, doc, h)
	}
}

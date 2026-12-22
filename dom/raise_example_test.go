package dom_test

import (
	"fmt"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

func ExampleDocument_Paste() {
	doc := dom.New()
	ctx := oneui.New(doc)
	ctx.Batch(func() {
		in := ctx.CreateElement("input")
		ctx.Insert(oneui.Root, in, oneui.Append)
		ctx.AddListener(in, "paste", func(e *oneui.Event) { fmt.Println("pasting", e.DataTransfer.Data("text")) })
		ctx.AddListener(in, "input", func(e *oneui.Event) { fmt.Println(e.InputType, e.Value) })
	})
	if err := doc.Paste("input", "hello", ""); err != nil {
		fmt.Println(err)
	}
	// Output:
	// pasting hello
	// insertFromPaste hello
}

//go:build oneui_reload

package main

import (
	"fmt"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/reload"
)

// reloadDemo swaps the template of h and prints the result.
func reloadDemo(ctx *oneui.Context, doc *dom.Document, h *Hello) {
	res, err := reload.Template(h, `<h1>Hi {Name}</h1>`)
	if err != nil || res.Status != reload.Applied {
		fmt.Println("reload failed:", err, res.Status)
		return
	}
	ctx.Commit()
	fmt.Println(doc.HTML())
}

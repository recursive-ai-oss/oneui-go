package ui_test

import (
	"fmt"

	"recursiveai.org/go/oneui/ui"
)

func ExampleTree_Frame() {
	tree := ui.NewTree(ui.MonospaceMeasurer{})
	if err := tree.SetViewport(200, 60, 1); err != nil {
		fmt.Println(err)
		return
	}
	screen := ui.Column().Padding(ui.Px(8))
	_ = screen.Add(ui.Label("Hello"))
	_ = tree.Root().Add(screen)
	list := tree.Frame()
	fmt.Println(len(list.TextRuns), list.TextRuns[0].Text)
	// Output: 1 Hello
}

func ExampleTweenSet() {
	var set ui.TweenSet
	var x float64
	if _, err := set.Number(0, 100, 1, func(v float64) { x = v }); err != nil {
		fmt.Println(err)
		return
	}
	_ = set.Advance(0.5) // half way, linear
	fmt.Println(x, set.ActiveCount())
	_ = set.Advance(0.5)
	fmt.Println(x, set.ActiveCount())
	// Output:
	// 50 1
	// 100 0
}

func ExampleParseEasing() {
	e, err := ui.ParseEasing("cubic-bezier(0.25, 0.1, 0.25, 1)")
	fmt.Printf("%v %.2f %.2f\n", err, e.Evaluate(0.5), e.Evaluate(1))
	// Output: <nil> 0.80 1.00
}

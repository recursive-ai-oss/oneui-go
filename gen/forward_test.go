package gen_test

import (
	"fmt"
	"testing"
)

const forwardGo = `package p

import "recursiveai.org/go/oneui"

type Kind string

type Comp struct {
	oneui.Base
	N     int    ` + "`oneui:\"state\"`" + `
	Name  string ` + "`oneui:\"state\"`" + `
	Items []int  ` + "`oneui:\"state\"`" + `
}

func (c *Comp) Do() {}

type Button struct {
	oneui.Base
	Label string ` + "`oneui:\"param\"`" + `
	Title string ` + "`oneui:\"param\"`" + `
	Look  Kind   ` + "`oneui:\"param\"`" + `
}

type Plain struct{ oneui.Base }
`

// TestElementDiagnostics checks the diagnostics of forward-attrs, <window> and <document>, the
// directive lines of other template languages, cursor values and keys that are the same for every
// row. A warning leaves the generated code in place.
func TestElementDiagnostics(t *testing.T) {
	base := map[string]string{"Button.html": `<button forward-attrs>{Label}</button>`, "Plain.html": `<p></p>`}
	cases := []struct {
		name, html, css, want string // want is "ID line:col", "warning ID line:col" or empty
	}{
		{"forwarded", `<Button id="a" data-n="{N}" class:on="{N > 0}" style:color="red" on:click="Do" Label="x" />`, "", ""},
		{"not on the target", `<Button href="x" />`, "", "OUI0089 1:9"},
		{"no target", `<Plain id="a" />`, "", "OUI0060 1:8"},
		{"marker with a value", `<p forward-attrs="x"></p>`, "", "OUI0088 1:4"},
		{"two markers", `<p forward-attrs></p><p forward-attrs></p>`, "", "OUI0088 1:25"},
		{"marker on a component", `<Plain forward-attrs />`, "", "OUI0088 1:8"},
		{"marker in each", `<template each="{Items}" item="x" key="{x}"><p forward-attrs></p></template>`, "", "OUI0088 1:48"},
		{"marker in if in each", `<template each="{Items}" item="x" key="{x}"><template if="{x > 0}"><p forward-attrs></p></template></template>`, "", "OUI0088 1:71"},
		{"marker in if", `<template if="{N > 0}"><p forward-attrs></p></template>`, "", ""},
		{"parameter in the wrong case", `<Button title="a" />`, "", "OUI0089 1:9"},
		{"escaped at sign", `<p>&#64;everyone</p>`, "", ""},
		{"vendor cursor", `<p></p>`, `p { cursor: -webkit-grab; cursor: grab; }`, ""},
		{"marker on a custom element", `<x-a forward-attrs></x-a>`, "", "OUI0088 1:6"},
		{"window", `<window on:resize="Do" on:keydown="Do" /><document on:visibilitychange="Do" />`, "", ""},
		{"window attribute", `<window id="a" />`, "", "OUI0087 1:9"},
		{"window content", `<window>x</window>`, "", "OUI0087 1:1"},
		{"not a window event", `<window on:fullscreenchangeZ="Do" />`, "", "OUI0020 1:12"},
		{"not an element event", `<p on:visibilitychange="Do"></p>`, "", "OUI0020 1:7"},
		{"directive line", "@using OneApp.Kit\n<p></p>", "", "OUI0085 1:1"},
		{"directive after a blank line", "\n  @inherits X\n<p></p>", "", "OUI0085 2:3"},
		{"at sign in text", "<p>a@example.org</p>\n@ 5", "", ""},
		{"cursor keyword", `<p></p>`, `p { cursor: col-resize; } p { cursor: url(a.png), pointer; }`, ""},
		{"cursor typo", `<p></p>`, `p { cursor: pointr; }`, "OUI0102 1:13"},
		{"touch-action", `<p></p>`, `p { touch-action: pan-x pinch-zoom; }`, ""},
		{"constant key", `<template each="{Items}" item="c" key="{N}"><p></p></template>`, "", "warning OUI0051 1:35"},
		{"named text parameter", `<Button Look="a-{N}" />`, "", ""},
		{"string for a named parameter", `<Button Look="{Name}" />`, "", "OUI0032 1:16"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"Comp.html": tc.html}
			for n, s := range base {
				files[n] = s
			}
			if tc.css != "" {
				files["Comp.css"] = tc.css
			}
			res := run(t, forwardGo, files)
			got := ""
			for _, d := range res.Diagnostics {
				got += fmt.Sprintf("%s %d:%d", d.ID, d.Line, d.Col)
			}
			for _, d := range res.Warnings {
				got += fmt.Sprintf("warning %s %d:%d", d.ID, d.Line, d.Col)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q: %v %v", got, tc.want, res.Diagnostics, res.Warnings)
			}
			if (len(res.Files) == 0) != (len(res.Diagnostics) > 0) {
				t.Fatalf("%d files with %d errors", len(res.Files), len(res.Diagnostics))
			}
		})
	}
}

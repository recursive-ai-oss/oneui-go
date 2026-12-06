package gen_test

import (
	"bytes"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/gen"
)

const proxyGo = `package p

import "recursiveai.org/go/oneui"

type Mode string

const (
	Light Mode = "Light"
	Dark  Mode = "Dark"
)

// PlayerProxy is the typed view of <x-player>.
//
//oneui:element x-player
//oneui:slot header
type PlayerProxy struct {
	Src         string
	Volume      *int
	Muted       bool
	Ratio       float64
	MaxItems    int
	URLValue    string
	ActiveTab   string ` + "`oneui:\"name=activeTab\"`" + `
	Mode        Mode
	Items       []int
	Duration    float64 ` + "`oneui:\"readonly\"`" + `
	TimeChanged oneui.Signal[string]
	Ended       oneui.Signal[struct{}]
	Moved       oneui.Signal[int]
	Probe       func() int
	Renamed     oneui.Signal[string] ` + "`oneui:\"name=name-changed\"`" + `
}

// PlainProxy has no slot declared, so every slot name is allowed.
//
//oneui:element x-plain
type PlainProxy struct {
	Label string
}

type Comp struct {
	oneui.Base
	Count  int     ` + "`oneui:\"state\"`" + `
	Name   string  ` + "`oneui:\"state\"`" + `
	Agree  bool    ` + "`oneui:\"state\"`" + `
	Ratio  float64 ` + "`oneui:\"state\"`" + `
	Nums   []int   ` + "`oneui:\"state\"`" + `
	Theme  Mode    ` + "`oneui:\"state\"`" + `
	Player oneui.ProxyRef[PlayerProxy]
	Search oneui.ElementRef
}

func (c *Comp) Inc()                    {}
func (c *Comp) OnStr(s string)          { c.SetName(s) }
func (c *Comp) OnInt(n int)             { c.SetCount(n) }
func (c *Comp) WithArg(e *oneui.Event)  {}
func (c *Comp) Give() int               { return 1 }
`

func runProxy(t *testing.T, html string) *gen.Result {
	t.Helper()
	return run(t, proxyGo, map[string]string{"Comp.html": html})
}

// TestProxyDiagnostics checks OUI0081 to OUI0084 and the checks that a typed element shares with
// others, each at its position.
func TestProxyDiagnostics(t *testing.T) {
	cases := []struct {
		name, id, html string
		line, col      int
	}{
		{"unknown property", "OUI0081", `<x-player nope="1"></x-player>`, 1, 11},
		{"read-only property", "OUI0081", `<x-player duration="1"></x-player>`, 1, 11},
		{"second of two", "OUI0081", `<x-player src="a" nope="1" volume="2"></x-player>`, 1, 19},
		{"second element", "OUI0081", `<x-player></x-player><x-plain label="a" colour="red"></x-plain>`, 1, 41},
		{"list property", "OUI0083", `<x-player items="{Nums}"></x-player>`, 1, 11},
		{"not a number", "OUI0083", `<x-player volume="loud"></x-player>`, 1, 11},
		{"not an enum member", "OUI0083", `<x-player mode="Purple"></x-player>`, 1, 11},
		{"not a boolean", "OUI0083", `<x-player muted="maybe"></x-player>`, 1, 11},
		{"mixed in a number", "OUI0083", `<x-player volume="1{Count}"></x-player>`, 1, 11},
		{"string where a number goes", "OUI0083", `<x-player volume="{Name}"></x-player>`, 1, 11},
		{"number where a bool goes", "OUI0083", `<x-player muted="{Count}"></x-player>`, 1, 11},
		{"unknown event", "OUI0082", `<x-player on:nothing="Inc"></x-player>`, 1, 14},
		{"event returning a value", "OUI0082", `<x-player on:probe="Inc"></x-player>`, 1, 14},
		{"go name of an event with a script name", "OUI0082", `<x-player on:name-changed="OnStr" on:renamed="OnStr"></x-player>`, 1, 38},
		{"handler missing", "OUI0021", `<x-player on:time-changed="Missing"></x-player>`, 1, 28},
		{"handler takes another type", "OUI0022", `<x-player on:time-changed="WithArg"></x-player>`, 1, 28},
		{"handler for an event with no argument", "OUI0022", `<x-player on:ended="OnStr"></x-player>`, 1, 21},
		{"handler takes the wrong scalar", "OUI0022", `<x-player on:time-changed="OnInt"></x-player>`, 1, 28},
		{"ref of another type", "OUI0032", `<x-player ref="{Search}"></x-player>`, 1, 17},
		{"proxy ref on a plain element", "OUI0032", `<p ref="{Player}">x</p>`, 1, 10},
		{"undeclared slot", "OUI0084", `<x-player><span slot="footer">x</span></x-player>`, 1, 17},
		{"one of two slots", "OUI0084", `<x-player><span slot="header">a</span><b slot="footer">b</b></x-player>`, 1, 42},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := runProxy(t, c.html)
			var got []string
			all := append(append([]gen.Diagnostic(nil), res.Diagnostics...), res.Warnings...)
			for _, d := range all {
				got = append(got, d.Error())
				if d.ID == c.id && d.Line == c.line && d.Col == c.col {
					if c.id == "OUI0084" && res.HasErrors() {
						t.Errorf("a warning stopped generation: %v", res.Diagnostics)
					}
					return
				}
			}
			t.Fatalf("want %s at %d:%d, got %v", c.id, c.line, c.col, got)
		})
	}
}

// A warning leaves the code in the result and the diagnostics empty.
func TestProxyWarningKeepsFiles(t *testing.T) {
	res := runProxy(t, `<x-player><span slot="footer">x</span></x-player>`)
	if res.HasErrors() || len(res.Warnings) != 1 || res.Warnings[0].ID != "OUI0084" || !res.Warnings[0].Warning || len(res.Files) == 0 || res.Err() != nil {
		t.Fatalf("%+v", res)
	}
}

func TestProxyAccepts(t *testing.T) {
	for name, html := range map[string]string{
		"literals":          `<x-player src="a.mp4" volume="3" ratio="0.5" max-items="5" mode="Dark"></x-player>`,
		"bare boolean":      `<x-player muted></x-player>`,
		"expressions":       `<x-player src="{Name}" volume="{Count}" muted="{Agree}" ratio="{Ratio}" mode="{Theme}"></x-player>`,
		"names":             `<x-player max-items="1" maxitems="1" MaxItems="1" activetab="x" active-tab="x" url-value="u"></x-player>`,
		"globals":           `<x-player id="p" class="c" style="color: red" title="t" tabindex="0" hidden part="p" data-x="1" aria-label="l"></x-player>`,
		"directives":        `<x-player class:on="{Agree}" style:color="{Name}"></x-player>`,
		"events":            `<x-player on:time-changed="OnStr" on:ended="Inc" on:moved="OnInt" on:name-changed="OnStr"></x-player>`,
		"event statements":  `<x-player on:time-changed="{Name = e}" on:moved="{Count = e}" on:ended="{Count++}"></x-player>`,
		"standard event":    `<x-player on:click="Inc"></x-player>`,
		"ref":               `<x-player ref="{Player}"></x-player>`,
		"slots":             `<x-player><span slot="header">{Name}</span><i>default</i></x-player>`,
		"any slot":          `<x-plain><span slot="whatever">x</span></x-plain>`,
		"mixed string":      `<x-player src="a{Count}b"></x-player>`,
		"handler no params": `<x-player on:time-changed="Inc"></x-player>`,
	} {
		t.Run(name, func(t *testing.T) {
			res := runProxy(t, html)
			if res.HasErrors() || len(res.Warnings) != 0 {
				t.Fatalf("%v %v", res.Diagnostics, res.Warnings)
			}
		})
	}
}

// The event variable of an inline statement has the type of the event's argument, and there is none
// for an event without one.
func TestProxyEventVariable(t *testing.T) {
	res := runProxy(t, `<x-player on:time-changed="{Count = e}"></x-player>`)
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].ID != "OUI0032" {
		t.Fatalf("assigning a string to an int: %v", res.Diagnostics)
	}
	res = runProxy(t, `<x-player on:ended="{Name = e}"></x-player>`)
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].ID != "OUI0031" {
		t.Fatalf("e with no argument: %v", res.Diagnostics)
	}
}

func TestProxyGeneratedShape(t *testing.T) {
	res := runProxy(t, `<x-player ref="{Player}" src="{Name}" volume="{Count}" muted max-items="5" mode="Dark"
  on:time-changed="OnStr" on:ended="Inc" on:moved="{Count = e}"></x-player>`)
	if res.HasErrors() {
		t.Fatal(res.Diagnostics)
	}
	code := string(res.Files["Comp_build_oneui.go"])
	for _, want := range []string{
		`rt.Typed(s, n1, "src", `, `func() string { return c.Name }`,
		`rt.Typed(s, n1, "volume", `, `func() float64 { return float64(c.Count) }`,
		`ctx.SetPropertyBool(n1, "muted", true)`, `ctx.SetPropertyNumber(n1, "maxItems", 5)`, `ctx.SetPropertyText(n1, "mode", "Dark")`,
		`rt.ProxyRef(s, &c.Player, n1)`, `rt.Proxy[PlayerProxy](s, n1, "x-player", &c.Player, func(p *PlayerProxy) {`,
		`rt.On(s, &p.TimeChanged, func(a string) { c.OnStr(a) })`, `rt.On(s, &p.Ended, func(struct{}) { c.Inc() })`,
		`rt.On(s, &p.Moved, func(e int) {`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	// Properties and events of a typed element are not DOM attributes or listeners.
	for _, not := range []string{`"time-changed"`, `rt.Listen`, `SetAttribute(n1, "src"`} {
		if strings.Contains(code, not) {
			t.Errorf("generated code has %q", not)
		}
	}
}

func TestProxyDeclarationErrors(t *testing.T) {
	for name, src := range map[string]string{
		"bad tag":      "package p\n\n//oneui:element Chart\ntype ChartProxy struct{ A string }\n",
		"not a struct": "package p\n\n//oneui:element x-chart\ntype ChartProxy int\n",
		"duplicate":    "package p\n\n//oneui:element x-chart\ntype A struct{}\n\n//oneui:element x-chart\ntype B struct{}\n",
	} {
		t.Run(name, func(t *testing.T) {
			res := run(t, src, map[string]string{})
			if len(res.Diagnostics) != 1 || res.Diagnostics[0].ID != "OUI0080" || res.Diagnostics[0].File != "source" {
				t.Fatalf("%v", res.Diagnostics)
			}
		})
	}
}

// A typed element is described by a proxy declared in another package of the module too.
func TestProxyInAnotherPackage(t *testing.T) {
	in := gen.Input{ImportPath: "example.test/app", Files: map[string]string{
		"app.go":       "package app\n\nimport (\n\t\"recursiveai.org/go/oneui\"\n\t\"example.test/app/widgets\"\n)\n\ntype Comp struct {\n\toneui.Base\n\tName string `oneui:\"state\"`\n\tChart oneui.ProxyRef[widgets.ChartProxy]\n}\n\nfunc (c *Comp) OnPick(s string) {}\n",
		"Comp.html":    `<x-chart ref="{Chart}" title="{Name}" kind="bar" on:picked="OnPick"></x-chart>`,
		"widgets/w.go": "package widgets\n\nimport \"recursiveai.org/go/oneui\"\n\n//oneui:element x-chart\ntype ChartProxy struct {\n\tKind string\n\tPicked oneui.Signal[string]\n}\n",
	}, Libraries: []gen.Library{{Dir: "widgets", ImportPath: "example.test/app/widgets", TypesOnly: true}}}
	res, err := gen.Generate(in)
	if err != nil || res.HasErrors() {
		t.Fatalf("%v %v", err, res.Diagnostics)
	}
	code := string(res.Files["Comp_build_oneui.go"])
	if !strings.Contains(code, `rt.Proxy[widgets.ChartProxy](s, n1, "x-chart", &c.Chart, func(p *widgets.ChartProxy) {`) ||
		!strings.Contains(code, `ctx.SetPropertyText(n1, "kind", "bar")`) {
		t.Errorf("generated code:\n%s", code)
	}
}

// Generated setters and notifiers can be called from template statements and callbacks, as a method
// written by hand can.
func TestGeneratedSettersInTemplates(t *testing.T) {
	res := run(t, baseGo, map[string]string{
		"Comp.html": `<button on:click="{SetCount(3)}">a</button><button on:click="{SetName("x"); NotifyItemsChanged()}">b</button>
<Child Title="t" OnPick="{func(v string) { SetName(v) }}" />`,
		"Other.html": `<slot name="a" />`,
	})
	if res.HasErrors() {
		t.Fatal(res.Diagnostics)
	}
	code := string(res.Files["Comp_build_oneui.go"])
	for _, want := range []string{"c.SetCount(3)", `c.SetName("x")`, "c.NotifyItemsChanged()", "c.SetName(v)"} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	for name, c := range map[string]struct{ html, id string }{
		"wrong argument type": {`<button on:click="{SetCount("x")}">a</button>`, "OUI0032"},
		"too many arguments":  {`<button on:click="{SetCount(1, 2)}">a</button>`, "OUI0032"},
		"not a state field":   {`<button on:click="{SetPlain(1)}">a</button>`, "OUI0031"},
		"unknown field":       {`<button on:click="{SetNope(1)}">a</button>`, "OUI0031"},
	} {
		t.Run(name, func(t *testing.T) {
			r := run(t, baseGo, map[string]string{"Comp.html": c.html, "Other.html": `<slot name="a" />`})
			if len(r.Diagnostics) == 0 || r.Diagnostics[0].ID != c.id {
				t.Fatalf("%v", r.Diagnostics)
			}
		})
	}
}

// The generated setter of an `each` row's list is callable from inside the block.
func TestGeneratedSettersInEach(t *testing.T) {
	res := run(t, baseGo, map[string]string{
		"Comp.html":  `<template each="{Items}" item="t" key="{t.ID}"><button on:click="{SetCount(t.ID)}">{t.Title}</button></template>`,
		"Other.html": `<slot name="a" />`,
	})
	if res.HasErrors() || !strings.Contains(string(res.Files["Comp_build_oneui.go"]), "c.SetCount(") {
		t.Fatalf("%v", res.Diagnostics)
	}
}

func FuzzGenerateProxy(f *testing.F) {
	for _, s := range []string{
		`<x-player src="{Name}" volume="{Count}" muted on:time-changed="OnStr" ref="{Player}"><i slot="header"></i></x-player>`,
		`<x-player on:ended="{Count = e}" nope=""></x-player>`, `<x-plain label="{Name}a{Count}"></x-plain>`, `<x-player mode="{Theme}" items="{Nums}">`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, html string) {
		in := gen.Input{Files: map[string]string{"comp.go": proxyGo, "Comp.html": html}, ImportPath: "example.test/p"}
		a, err := gen.Generate(in)
		if err != nil {
			return
		}
		b, _ := gen.Generate(in)
		if len(a.Diagnostics) != len(b.Diagnostics) || len(a.Warnings) != len(b.Warnings) || len(a.Files) != len(b.Files) {
			t.Fatalf("two runs differ")
		}
		for n, c := range a.Files {
			if !bytes.Equal(c, b.Files[n]) {
				t.Fatalf("%s differs between runs", n)
			}
		}
	})
}

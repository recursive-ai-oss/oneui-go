package gen_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/gen"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const baseGo = `package p

import "recursiveai.org/go/oneui"

type Todo struct {
	ID    int
	Title string
	Done  bool
	Box   oneui.ElementRef
}

func (t Todo) Label(prefix string) string { return prefix + t.Title }

type Comp struct {
	oneui.Base
	Count int    ` + "`oneui:\"state\"`" + `
	Name  string ` + "`oneui:\"state\"`" + `
	Agree bool   ` + "`oneui:\"state\"`" + `
	Items []Todo ` + "`oneui:\"state\"`" + `
	Box   oneui.ElementRef
	Plain int
}

func (c *Comp) Inc()                      {}
func (c *Comp) Pick(e *oneui.Event)  {}
func (c *Comp) Two(a, b int)              {}
func (c *Comp) Give() int                 { return 1 }

type Other struct {
	oneui.Base
	Title string ` + "`oneui:\"param\"`" + `
}

type Child struct {
	oneui.Base
	Title string ` + "`oneui:\"param,required\"`" + `
	Size  int    ` + "`oneui:\"param\"`" + `
	OnPick func(string) ` + "`oneui:\"param\"`" + `
}
`

func run(t *testing.T, goSrc string, files map[string]string) *gen.Result {
	t.Helper()
	in := gen.Input{Files: map[string]string{"comp.go": goSrc}, ImportPath: "example.test/p", Strict: true}
	for n, c := range files {
		in.Files[n] = c
	}
	res, err := gen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestDiagnostics checks, for each diagnostic the generator reports, that a bad template fails
// with that ID at that position.
func TestDiagnostics(t *testing.T) {
	cases := []struct {
		name, id string
		html     string
		css      string
		goSrc    string
		line     int
		col      int
	}{
		{name: "mismatched close", id: "OUI0004", html: "<div>\n  <p>text\n</div>", line: 3, col: 1},
		{name: "unknown element", id: "OUI0010", html: "<div></div>\n<blink>x</blink>", line: 2, col: 1},
		{name: "unknown attribute", id: "OUI0011", html: `<div foo="1"></div>`, line: 1, col: 6},
		{name: "unknown directive", id: "OUI0012", html: `<div foo:bar="1"></div>`, line: 1, col: 6},
		{name: "script", id: "OUI0013", html: `<script></script>`, line: 1, col: 1},
		{name: "onclick", id: "OUI0014", html: `<button onclick="Inc">x</button>`, line: 1, col: 9},
		{name: "dynamic style", id: "OUI0015", html: `<div style="color: {Name}"></div>`, line: 1, col: 6},
		{name: "unknown event", id: "OUI0020", html: `<button on:clik="Inc">x</button>`, line: 1, col: 12},
		{name: "unknown handler", id: "OUI0021", html: `<button on:click="Nope">x</button>`, line: 1, col: 19},
		{name: "handler returns", id: "OUI0022", html: `<button on:click="Give">x</button>`, line: 1, col: 19},
		{name: "class without braces", id: "OUI0030", html: `<p class:big="Count">x</p>`, line: 1, col: 4},
		{name: "unknown field", id: "OUI0031", html: `<p>{Nope}</p>`, line: 1, col: 5},
		{name: "wrong type", id: "OUI0032", html: `<template if="{Count}"><p>x</p></template>`, line: 1, col: 16},
		{name: "bind on div", id: "OUI0040", html: `<div bind:value="Name"></div>`, line: 1, col: 6},
		{name: "bind to expression", id: "OUI0041", html: `<input bind:value="Name + 1">`, line: 1, col: 20},
		{name: "else without if", id: "OUI0050", html: `<p>x</p><template else><p>y</p></template>`, line: 1, col: 19},
		{name: "each without key", id: "OUI0051", html: `<template each="{Items}" item="t"><p>{t.Title}</p></template>`, line: 1, col: 1},
		{name: "plain template", id: "OUI0052", html: `<template><p>x</p></template>`, line: 1, col: 1},
		{name: "unknown parameter", id: "OUI0060", html: `<Child Title="a" Nope="b" />`, line: 1, col: 18},
		{name: "missing parameter", id: "OUI0061", html: `<Child />`, line: 1, col: 1},
		{name: "bad parameter value", id: "OUI0062", html: `<Child Title="a" Size="big" />`, line: 1, col: 18},
		{name: "unknown row method", id: "OUI0031", html: `<template each="{Items}" item="t" key="{t.ID}"><p>{t.Nope()}</p></template>`, line: 1, col: 54},
		{name: "row method arguments", id: "OUI0032", html: `<template each="{Items}" item="t" key="{t.ID}"><p>{t.Label()}</p></template>`, line: 1, col: 52},
		{name: "callback signature", id: "OUI0032", html: `<Child Title="a" OnPick="{func() { Inc() }}" />`, line: 1, col: 27},
		{name: "unknown slot", id: "OUI0063", html: `<Other Title="t"><template slot="zzz">x</template></Other>`, line: 1, col: 28},
		{name: "invalid custom element name", id: "OUI0080", html: `<x-Chart></x-Chart>`, line: 1, col: 1},
		{name: "reserved custom element name", id: "OUI0080", html: `<p>a</p><font-face></font-face>`, line: 1, col: 9},
		{name: "ref in a list of values", id: "OUI0070", html: `<template each="{Items}" item="t" key="{t.ID}"><p ref="{t.Box}">x</p></template>`, line: 1, col: 51},
		{name: "ref to a plain field", id: "OUI0070", html: `<p ref="Plain">x</p>`, line: 1, col: 4},
		{name: "css bad syntax", id: "OUI0100", html: `<p>x</p>`, css: `p { color: red;`, line: 1, col: 3},
		{name: "css unknown property", id: "OUI0101", html: `<p>x</p>`, css: `p { colour: red; }`, line: 1, col: 5},
		{name: "css bad value", id: "OUI0102", html: `<p>x</p>`, css: `p { flex-direction: sideways; }`, line: 1, col: 21},
		{name: "no component", id: "OUI0001", html: `<p>x</p>`, goSrc: `package p`, line: 1, col: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := baseGo
			if c.goSrc != "" {
				src = c.goSrc
			}
			files := map[string]string{}
			name := "Comp"
			if c.id == "OUI0001" {
				name = "Orphan"
			}
			files[name+".html"] = c.html
			files["Other.html"] = `<slot name="a" />`
			if c.css != "" {
				files[name+".css"] = c.css
			}
			res := run(t, src, files)
			var got []string
			for _, d := range res.Diagnostics {
				got = append(got, d.Error())
				if d.ID == c.id && (d.Line == c.line && d.Col == c.col) {
					return
				}
			}
			t.Fatalf("want %s at %d:%d, got %v", c.id, c.line, c.col, got)
		})
	}
}

// TestGolden compares the generated files with the committed ones and checks that a second run is
// byte-identical.
func TestGolden(t *testing.T) {
	for _, name := range []string{"counter", "custom", "proxy"} {
		t.Run(name, func(t *testing.T) { golden(t, name) })
	}
}

func golden(t *testing.T, name string) {
	dir := filepath.Join("testdata", name)
	in := gen.Input{Files: map[string]string{}, ImportPath: "example.test/" + name}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		in.Files[e.Name()] = string(b)
	}
	first, err := gen.Generate(in)
	if err != nil || first.HasErrors() {
		t.Fatalf("generate: %v %v", err, first.Diagnostics)
	}
	second, _ := gen.Generate(in)
	var names []string
	for n := range first.Files {
		names = append(names, n)
		if !bytes.Equal(first.Files[n], second.Files[n]) {
			t.Errorf("%s differs between two runs", n)
		}
	}
	sort.Strings(names)
	gold := filepath.Join(dir, "golden")
	if *update {
		os.MkdirAll(gold, 0o755)
	}
	for _, n := range names {
		p := filepath.Join(gold, n+".golden")
		if *update {
			if err := os.WriteFile(p, first.Files[n], 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("missing golden file %s (run with -update): %v", p, err)
		}
		if !bytes.Equal(want, first.Files[n]) {
			t.Errorf("%s does not match %s (run with -update after checking the change)", n, p)
		}
	}
	if !*update {
		ents, _ := os.ReadDir(gold)
		if len(ents) != len(names) {
			t.Errorf("golden folder has %d files, generator wrote %d", len(ents), len(names))
		}
	}
	for n, b := range first.Files {
		if strings.Contains(string(b), "math/rand") || strings.Contains(string(b), "time.Now") {
			t.Errorf("%s depends on something that varies", n)
		}
	}
}

// A Go syntax error comes back as a *Diagnostic with a real position and no
// OUI id; template problems are in the result and Err wraps ErrDiagnostics.
func TestErrorShapes(t *testing.T) {
	_, err := gen.Generate(gen.Input{Files: map[string]string{"b.go": "package p\n\nfunc (\n"}})
	var d *gen.Diagnostic
	if !errors.As(err, &d) || d.ID != "" || d.File != "b.go" || d.Line != 3 || d.Col == 0 {
		t.Fatalf("Go syntax error: %#v (%v)", d, err)
	}
	if want := fmt.Sprintf("b.go:%d:%d: ", d.Line, d.Col); !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("error text %q does not start with %q", err.Error(), want)
	}
	res := run(t, baseGo, map[string]string{"Comp.html": `<p>{Nope}</p>`})
	rerr := res.Err()
	if !errors.Is(rerr, gen.ErrDiagnostics) || !errors.As(rerr, &d) || d.ID != "OUI0031" {
		t.Fatalf("Result.Err: %v", rerr)
	}
	clean := run(t, baseGo, map[string]string{"Comp.html": `<p>{Count}</p>`})
	if clean.Err() != nil {
		t.Fatalf("clean run: %v", clean.Err())
	}
}

// FuzzGenerate feeds arbitrary template text to the generator: it must answer with diagnostics or
// code, never panic, and give the same answer twice.
func FuzzGenerate(f *testing.F) {
	for _, s := range []string{
		`<x-chart a="{Count}" on:value-changed="Inc" style:color="red"><i slot="a">t</i></x-chart>`,
		`<x-Chart></x-Chart>`, `<font-face/>`, `<x->`, `<template each="{Items}" item="t" key="{t.ID}"><b ref="{t.Box}"></b></template>`,
		`<p>{Count}</p><Child Title="a"/>`, `<div style:color="">`, `<template if="{nil}">`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, html string) {
		in := gen.Input{Files: map[string]string{"comp.go": baseGo, "Comp.html": html, "Other.html": `<slot name="a" />`}, ImportPath: "example.test/p"}
		a, err := gen.Generate(in)
		if err != nil {
			return
		}
		b, _ := gen.Generate(in)
		if len(a.Diagnostics) != len(b.Diagnostics) || len(a.Files) != len(b.Files) {
			t.Fatalf("two runs differ")
		}
		for n, c := range a.Files {
			if !bytes.Equal(c, b.Files[n]) {
				t.Fatalf("%s differs between runs", n)
			}
		}
	})
}

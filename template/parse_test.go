package template

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// dump renders a tree compactly so a test can compare it with a string.
func dump(nodes []Node) string {
	var b strings.Builder
	for _, n := range nodes {
		switch n := n.(type) {
		case *Text:
			b.WriteString("\"")
			for _, p := range n.Parts {
				if p.Expr != nil {
					fmt.Fprintf(&b, "{%s}", p.Expr.Src)
				} else {
					b.WriteString(p.Lit)
				}
			}
			b.WriteString("\"")
		case *Element:
			b.WriteString("<" + n.Tag)
			for _, a := range n.Attrs {
				b.WriteString(" " + a.Name)
				if a.HasValue {
					b.WriteString("=")
					for _, p := range a.Value {
						if p.Expr != nil {
							fmt.Fprintf(&b, "{%s}", p.Expr.Src)
						} else {
							b.WriteString(p.Lit)
						}
					}
				}
			}
			b.WriteString(">")
			b.WriteString(dump(n.Children))
			b.WriteString("</>")
		}
	}
	return b.String()
}

func TestParseShapes(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`<p>Hello {Name}!</p>`, `<p>"Hello {Name}!"</></p>`[0:0] + `<p>"Hello {Name}!"</>`},
		{"<div>\n  <p>text</p>\n</div>", `<div><p>"text"</></>`},
		{"<b>a</b> <i>b</i>", `<b>"a"</>" "<i>"b"</>`},
		{"<p>  a   b  </p>", `<p>" a b "</>`},
		{"<p>\n  a\n  b\n</p>", `<p>"a b"</>`},
		{`<p>{{ {Count} }}</p>`, `<p>"{ {Count} }"</>`},
		{`<input type=text disabled>`, `<input type=text disabled></>`},
		{`<a title='say "{Name}"' />`, `<a title=say "{Name}"></>`},
		{`<p title="{Name == "a"}">x</p>`, `<p title={Name == "a"}>"x"</>`},
		{`<p>{ func() string { return "}" }() }</p>`, `<p>"{ func() string { return "}" }() }"</>`},
		{`<p>a &amp; b &lt; &#65;</p>`, `<p>"a & b < A"</>`},
		{`<!-- c --><br /><hr>`, `<br></><hr></>`},
		{`<svg viewBox="0 0 1 1"><linearGradient /></svg>`, `<svg viewBox=0 0 1 1><linearGradient></></>`},
	} {
		tpl, err := Parse(tc.in)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if got := dump(tpl.Children); got != tc.want {
			t.Errorf("%q:\n got %s\nwant %s", tc.in, got, tc.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		in        string
		line, col int
	}{
		{"<div>\n  <p>text\n</div>", 3, 1},
		{"<div><p>text</p>", 1, 1},
		{"<p>{Count</p>", 1, 4},
		{"<p>x</p></div>", 1, 9},
		{"<br></br>", 1, 5},
		{"<p title=\"x>y</p>", 1, 4},
		{"<p {a", 1, 1},
		{"<!-- never closed", 1, 1},
		{"<p title=\"{a\">", 1, 11},
	} {
		_, err := Parse(tc.in)
		if err == nil {
			t.Errorf("%q: no error", tc.in)
			continue
		}
		var te *Error
		if !errors.As(err, &te) || !errors.Is(err, ErrSyntax) || te.ID != "OUI0004" || te.Line != tc.line || te.Col != tc.col {
			t.Errorf("%q: got %v, want OUI0004 at %d:%d", tc.in, err, tc.line, tc.col)
		}
	}
}

func TestPositionsCountCodePoints(t *testing.T) {
	tpl, err := Parse("<p>é€😀</p><b>{x}</b>")
	if err != nil {
		t.Fatal(err)
	}
	b := tpl.Children[1].(*Element)
	if b.Pos.Col != 11 {
		t.Errorf("column of <b> = %d, want 11 (code points, not bytes)", b.Pos.Col)
	}
}

func TestLimits(t *testing.T) {
	deep := strings.Repeat("<div>", MaxDepth+10) + strings.Repeat("</div>", MaxDepth+10)
	if _, err := Parse(deep); err == nil {
		t.Error("deeply nested template accepted")
	}
	if _, err := Parse(strings.Repeat("x", MaxSource+1)); err == nil {
		t.Error("oversized template accepted")
	}
	// many unmatched braces must stay linear: this finishes at once
	if _, err := Parse(strings.Repeat("{", 100001)); err == nil {
		t.Error("unterminated braces accepted")
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		`<p>Hello {Name}!</p>`, "<div>\n<p>x</p>\n</div>", `<input class:a="{X}" on:click="{n++}" bind:value=Name>`,
		`<template each="{Items}" item="t" key="{t.ID}"><li>{t.Title}</li></template>`, `<a title='{"}"}'>`, "<!-- x -->{{}}",
		`<svg viewBox="0 0 1 1"><path d="M0 0"/></svg>`, `<p>&amp;&#x41;&bogus;</p>`, `{`, `<`, `</`, `<p a=`, "\"{'",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		tpl, err := Parse(s)
		if (tpl == nil) == (err == nil) {
			t.Fatalf("want exactly one of tree and error for %q", s)
		}
		var te *Error
		if err != nil && (!errors.As(err, &te) || te.Line < 1 || te.Col < 1) {
			t.Fatalf("bad position %v for %q", err, s)
		}
	})
}

func BenchmarkParse(b *testing.B) {
	src := strings.Repeat(`<div class="row" class:on="{Active}"><span>{Item.Title}</span><button on:click="Remove">x</button></div>`+"\n", 200)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	if _, err := Parse(src); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		Parse(src)
	}
}

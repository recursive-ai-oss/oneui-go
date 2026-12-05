package bench_test

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"testing"

	templgen "github.com/a-h/templ/generator"
	templparser "github.com/a-h/templ/parser/v2"
	"recursiveai.org/go/oneui/gen"
)

// genSource is one template of n sections. Each section is a heading, a
// conditional note and a keyed list of rows with a class toggle, an
// interpolated attribute and an event handler, written once as a oneui
// template and once as a templ template with the same structure.
type genSource struct {
	oneuiHTML, oneuiGo, templ string
}

func makeGenSource(n int) genSource {
	var h, g, t strings.Builder
	g.WriteString("type Row struct {\n\tID    int\n\tLabel string\n\tDone  bool\n}\n\n")
	g.WriteString("type Page struct {\n\toneui.Base\n")
	t.WriteString("templ Page(")
	for i := range n {
		if i > 0 {
			t.WriteString(", ")
		}
		fmt.Fprintf(&t, "title%d string, show%d bool, rows%d []Row", i, i, i)
	}
	t.WriteString(") {\n")
	h.WriteString("<main>\n")
	for i := range n {
		fmt.Fprintf(&g, "\tTitle%d string `oneui:\"state\"`\n\tShow%d bool `oneui:\"state\"`\n\tRows%d []Row `oneui:\"state\"`\n", i, i, i)
		fmt.Fprintf(&h, `  <section>
    <h2>{Title%[1]d}</h2>
    <template if="{Show%[1]d}"><p class="note">Showing {Title%[1]d}</p></template>
    <ul>
      <template each="{Rows%[1]d}" item="r" key="{r.ID}">
        <li class="row" class:done="{r.Done}" on:click="{Pick(r.ID)}"><span class="id">{r.ID}</span><a href="#/{r.ID}">{r.Label}</a></li>
      </template>
    </ul>
  </section>
`, i)
		fmt.Fprintf(&t, `	<section>
		<h2>{ title%[1]d }</h2>
		if show%[1]d {
			<p class="note">Showing { title%[1]d }</p>
		}
		<ul>
			for _, r := range rows%[1]d {
				<li class={ "row", templ.KV("done", r.Done) } onclick={ pick(r.ID) }><span class="id">{ strconv.Itoa(r.ID) }</span><a href={ templ.SafeURL("#/" + strconv.Itoa(r.ID)) }>{ r.Label }</a></li>
			}
		</ul>
	</section>
`, i)
	}
	g.WriteString("}\n\nfunc (p *Page) Pick(id int) {}\n")
	h.WriteString("</main>\n")
	t.WriteString("}\n\nscript pick(id int) {\n\tconsole.log(id)\n}\n")
	return genSource{
		oneuiHTML: h.String(),
		oneuiGo:   "package app\n\nimport \"recursiveai.org/go/oneui\"\n\n" + g.String(),
		templ:     "package app\n\nimport \"strconv\"\n\ntype Row struct {\n\tID    int\n\tLabel string\n\tDone  bool\n}\n\n" + t.String(),
	}
}

// BenchmarkGenerate times the compiler of each library on one template: from
// source text to checked, formatted Go. The sizes are the number of sections.
func BenchmarkGenerate(b *testing.B) {
	for _, n := range []int{1, 5, 20} {
		s := makeGenSource(n)
		in := gen.Input{
			Files:      map[string]string{"Page.html": s.oneuiHTML, "page.go": s.oneuiGo},
			ImportPath: "example.test/app",
		}
		if res, err := gen.Generate(in); err != nil || res.HasErrors() {
			b.Fatalf("oneui rejects the %d-section template: %v %v", n, err, res.Err())
		}
		tf, err := templparser.ParseString(s.templ)
		if err != nil {
			b.Fatalf("templ rejects the %d-section template: %v", n, err)
		}
		var out bytes.Buffer
		if _, err := templgen.Generate(tf, &out); err != nil {
			b.Fatal(err)
		}
		if _, err := format.Source(out.Bytes()); err != nil {
			b.Fatalf("templ output does not format: %v", err)
		}
		b.Run(fmt.Sprintf("oneui/sections=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := gen.Generate(in); err != nil {
					b.Fatal(err)
				}
			}
		})
		// templ: parse, generate and gofmt, the steps `templ generate` runs per file.
		b.Run(fmt.Sprintf("templ/sections=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tf, err := templparser.ParseString(s.templ)
				if err != nil {
					b.Fatal(err)
				}
				var out bytes.Buffer
				if _, err := templgen.Generate(tf, &out); err != nil {
					b.Fatal(err)
				}
				if _, err := format.Source(out.Bytes()); err != nil {
					b.Fatal(err)
				}
			}
		})
		// templ without the gofmt step, to show its share.
		b.Run(fmt.Sprintf("templ-nofmt/sections=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tf, err := templparser.ParseString(s.templ)
				if err != nil {
					b.Fatal(err)
				}
				var out bytes.Buffer
				if _, err := templgen.Generate(tf, &out); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

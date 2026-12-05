package gen_test

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/oneui/gen"
)

// BenchmarkGenerate measures one run of the generator over a component with an if block, an each
// block, two-way binding, a stylesheet and handlers.
func BenchmarkGenerate(b *testing.B) {
	dir := filepath.Join("testdata", "counter")
	in := gen.Input{Files: map[string]string{}, ImportPath: "example.test/counter"}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() {
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				b.Fatal(err)
			}
			in.Files[e.Name()] = string(data)
		}
	}
	if res, err := gen.Generate(in); err != nil || res.HasErrors() {
		b.Fatal(err, res.Diagnostics)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := gen.Generate(in); err != nil {
			b.Fatal(err)
		}
	}
}

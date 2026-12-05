package renderdiff

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/oneuitest"
)

// TestRenderHTMLMatchesMount holds RenderHTML to the reference document: for each state of each
// component, its output is byte-identical to the document's serialisation after a mount.
func TestRenderHTMLMatchesMount(t *testing.T) {
	items := []Item{
		{ID: 1, Title: `a "q" <b> & c`, Done: true, Tags: []string{"x", "y&z"}},
		{ID: 2, Title: "", Tags: nil},
		{ID: 3, Title: "é\u00a0nbsp", Done: true},
	}
	cases := map[string]func() oneui.Component{
		"zero":  func() oneui.Component { return &Page{} },
		"one":   func() oneui.Component { return &Page{Count: 1, Title: "t", Color: "green"} },
		"level": func() oneui.Component { return &Page{Count: 2, Open: true, Extra: "e1 e2  e1", On: true} },
		"many": func() oneui.Component {
			return &Page{Count: 7, Title: `<&">`, Items: items, Names: []string{"n1", "n2"}}
		},
		"numbers":    func() oneui.Component { return &Page{Count: -5, Ratio: 2.5, Big: 1 << 40, Color: "x y", Extra: `"`} },
		"class-dup":  func() oneui.Component { return &Page{Count: 3, Open: true, Extra: "open wide page"} },
		"card":       func() oneui.Component { return &Card{Title: "t<", Level: 5, Mark: "m"} },
		"card-empty": func() oneui.Component { return &Card{Title: ""} },
		"card-notes": func() oneui.Component { return &Card{Title: "n", Notes: "a&b"} },
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			c := mk()
			var sb strings.Builder
			if err := oneui.RenderHTML(&sb, c); err != nil {
				t.Fatal(err)
			}
			page := oneuitest.Mount(t, c)
			if got, want := sb.String(), page.HTML(); got != want {
				t.Errorf("RenderHTML differs from the mounted document\nRenderHTML: %s\nmount:      %s", got, want)
			}
		})
	}
}

type handMade struct{ oneui.Base }

func (*handMade) Build(parent, before oneui.NodeID) {}
func (*handMade) Update(uint64)                     {}

// A component without a RenderHTML method is reported, not skipped.
func TestRenderHTMLNotRenderable(t *testing.T) {
	var sb strings.Builder
	if err := oneui.RenderHTML(&sb, &handMade{}); err == nil || !strings.Contains(err.Error(), "RenderHTML") {
		t.Fatalf("error %v", err)
	}
}

type failWriter struct{ n int }

func (f *failWriter) Write(p []byte) (int, error) { f.n++; return 0, errWrite }

var errWrite = &writeErr{}

type writeErr struct{}

func (*writeErr) Error() string { return "write failed" }

// The first write error comes back, and a render large enough to flush more than once stops
// writing after it.
func TestRenderHTMLWriteError(t *testing.T) {
	items := make([]Item, 5000)
	for i := range items {
		items[i] = Item{ID: i, Title: strings.Repeat("x", 40)}
	}
	fw := &failWriter{}
	err := (&Page{Count: 9, Items: items}).RenderHTML(fw)
	if err != errWrite {
		t.Fatalf("error %v", err)
	}
	if fw.n != 1 {
		t.Errorf("%d writes after the first failed", fw.n-1)
	}
}

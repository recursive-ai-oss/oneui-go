package renderdiff

import (
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/internal/htmlnorm"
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
			if got, want := sb.String(), htmlnorm.Doc(page.HTML()); got != want {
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

// FuzzRenderHTML renders a Page whose text, class and style inputs are arbitrary strings and
// compares it with the mounted document, for escaping, class-token and style differences.
func FuzzRenderHTML(f *testing.F) {
	f.Add("t", "a b", "red", "n", 3, true)
	f.Add(`<&">`, "open  wide\tx", "", "\u00a0é", 0, false)
	f.Add("", "\x00 \f", "a;b", "&amp;", -1, true)
	f.Fuzz(func(t *testing.T, title, extra, color, tag string, count int, open bool) {
		if len(title)+len(extra)+len(color)+len(tag) > 1<<12 {
			t.Skip()
		}
		if strings.Contains(title+extra+color+tag, ".value=") || strings.Contains(title+extra+color+tag, ".checked=") {
			t.Skip("the normalisation reads these in text")
		}
		if !utf8.ValidString(title + extra + color + tag) {
			t.Skip("the reference document keeps invalid UTF-8 as is, which this comparison does not need")
		}
		p := &Page{Title: title, Extra: extra, Color: color, Count: count, Open: open,
			Items: []Item{{ID: 1, Title: title, Done: open, Tags: []string{tag}}}, Names: []string{tag}}
		var sb strings.Builder
		if err := p.RenderHTML(&sb); err != nil {
			t.Fatal(err)
		}
		page := oneuitest.Mount(t, p)
		if got, want := sb.String(), htmlnorm.Doc(page.HTML()); got != want {
			t.Fatalf("RenderHTML differs from the mounted document\nRenderHTML: %s\nmount:      %s", got, want)
		}
	})
}

// Renders of different components may run at the same time (run with -race).
func TestRenderHTMLConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := &Page{Count: i, Items: []Item{{ID: i, Title: "t"}}}
			for range 50 {
				var sb strings.Builder
				if err := p.RenderHTML(&sb); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

package feed_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/examples/feed"
	"recursiveai.org/go/oneui/oneuitest"
)

// TestForwardedAttributes runs in both builds (go test, and go test -tags oneui_reload).
func TestForwardedAttributes(t *testing.T) {
	f := &feed.Feed{Kind: "quiet", Fade: "0.5"}
	page := oneuitest.Mount(t, f)
	save := func() string {
		n, err := page.Doc.Query("#save")
		if err != nil {
			t.Fatalf("%v in %s", err, page.HTML())
		}
		return n.HTML()
	}
	want := `<button class="btn primary wide quiet" aria-label="Save" data-kind="quiet" data-presses="0" id="save" style="color: red; margin-left: 4px; opacity: 0.5">Save</button>`
	if got := save(); got != want {
		t.Fatalf("mounted\n %s\nwant\n %s", got, want)
	}
	var b strings.Builder
	if err := oneui.RenderHTML(&b, &feed.Feed{Kind: "quiet", Fade: "0.5"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), want) {
		t.Fatalf("rendered %s", b.String())
	}

	// Each side's classes change on their own, and the caller's style wins.
	f.SetKind("loud")
	f.SetPinned(true)
	f.SetFade("")
	page.Ctx.Commit()
	if got := save(); !strings.Contains(got, `class="btn primary wide loud busy"`) || strings.Contains(got, "opacity") {
		t.Fatalf("after a change: %s", got)
	}

	page.Click("#save")
	if f.Saves != 1 || !strings.Contains(save(), `data-presses="1"`) {
		t.Fatalf("%d saves: %s", f.Saves, save())
	}

	page.Type("input.field", "go")
	if f.Query != "go" || page.Text("p.query") != "go" {
		t.Fatalf("query %q", f.Query)
	}
}

// TestWindowAndDocumentListeners also runs in both builds.
func TestWindowAndDocumentListeners(t *testing.T) {
	f := &feed.Feed{Listening: true}
	page := oneuitest.Mount(t, f)
	if !page.Doc.WindowListens("keydown") || !page.Doc.DocumentListens("visibilitychange") {
		t.Fatal("not listening")
	}
	page.Doc.RaiseOnWindow(changeset.Event{Type: "keydown", Key: "b"})
	page.Press("#save", "x") // a key on an element bubbles to the window
	if f.Keys != 2 {
		t.Fatalf("%d keys", f.Keys)
	}
	page.Doc.RaiseOnWindow(changeset.Event{Type: "resize", InnerWidth: 640})
	page.Doc.RaiseOnDocument(changeset.Event{Type: "visibilitychange", Hidden: true})
	if f.Width != 640 || !f.Away {
		t.Fatalf("width %v away %v", f.Width, f.Away)
	}
	f.SetListening(false)
	page.Ctx.Commit()
	if page.Doc.WindowListens("keydown") || page.Doc.DocumentListens("visibilitychange") {
		t.Fatal("the listeners outlived their block")
	}
	if err := page.Ctx.Err(); err != nil {
		t.Fatal(err)
	}
}

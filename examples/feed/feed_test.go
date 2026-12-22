package feed_test

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/feed"
	"recursiveai.org/go/oneui/oneuitest"
)

func messages(ids ...string) []*feed.Message {
	var out []*feed.Message
	for _, id := range ids {
		out = append(out, &feed.Message{ID: id, Text: "text " + id})
	}
	return out
}

// TestCallbacksAndNamedParams runs in both builds (go test, and go test -tags oneui_reload).
func TestCallbacksAndNamedParams(t *testing.T) {
	f := &feed.Feed{Messages: messages("a", "b"), Kind: "quiet"}
	page := oneuitest.Mount(t, f)
	if html := page.HTML(); !strings.Contains(html, `class="tone-quiet"`) || !strings.Contains(html, `data-tone="loud"`) {
		t.Fatalf("named string parameters: %s", html)
	}
	f.SetKind("loud")
	page.Ctx.Commit()
	if html := page.HTML(); !strings.Contains(html, `class="tone-loud"`) {
		t.Fatalf("text built for a named parameter did not follow the state: %s", html)
	}
	page.Click(`button[data-id=b]`)
	if f.Picked != "b loud" || !f.Pinned {
		t.Fatalf("picked %q pinned %v", f.Picked, f.Pinned)
	}
}

// TestJumpToAKey scrolls to a row by the ID of its item and receives the list's
// scroll event, also for a row added after the mount.
func TestJumpToAKey(t *testing.T) {
	f := &feed.Feed{Messages: messages("a", "b")}
	page := oneuitest.Mount(t, f)
	f.SetMessages(append(f.Messages, messages("c")...))
	page.Ctx.Commit()
	if err := page.Doc.SetBox("ul", changeset.Rect{W: 100, H: 100}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"a", "b", "c"} {
		if err := page.Doc.SetBox("li[data-id="+id+"]", changeset.Rect{Y: float64(i) * 80, W: 100, H: 80}); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Doc.SetScrollMetrics("ul", changeset.ScrollMetrics{ClientWidth: 100, ClientHeight: 100, ScrollWidth: 100, ScrollHeight: 240}); err != nil {
		t.Fatal(err)
	}
	if !f.Jump("c") {
		t.Fatal("no row for c")
	}
	page.Ctx.Commit()
	ul, err := page.Doc.Query("ul")
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := page.Doc.ScrollMetrics(ul.ID()); m.ScrollTop != 140 || f.Scrolls != 1 {
		t.Fatalf("scrollTop %v after %d scroll events: %s", m.ScrollTop, f.Scrolls, page.HTML())
	}
	if f.Jump("zz") {
		t.Fatal("a row for an unknown ID")
	}
}

// TestDuplicateKeyIsReported: the error names the key, and the list keeps what
// it showed.
func TestDuplicateKeyIsReported(t *testing.T) {
	var reported error
	d := dom.New()
	ctx := oneui.New(d, oneui.WithErrorHandler(func(err error) { reported = err }))
	f := &feed.Feed{Messages: messages("a", "b")}
	if err := ctx.Mount(f); err != nil {
		t.Fatal(err)
	}
	f.SetMessages(messages("a", "x", "x"))
	ctx.Commit()
	if !errors.Is(reported, oneui.ErrDuplicateKey) || !strings.Contains(reported.Error(), "rows 1 and 2 both have the key x") {
		t.Fatalf("reported %v", reported)
	}
	if html := d.HTML(); !strings.Contains(html, "text b") || strings.Contains(html, "text x") {
		t.Fatalf("the list changed: %s", html)
	}
}

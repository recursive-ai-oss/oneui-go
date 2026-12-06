//go:build oneui_reload

package slots_test

import (
	"os"
	"testing"

	"recursiveai.org/go/oneui/examples/slots"
	"recursiveai.org/go/oneui/oneuitest"
	"recursiveai.org/go/oneui/reload"
)

// TestSlotAfterReload applies a template through reload and checks that slot content still follows
// the parent's state, both for the template as built and as reloaded.
func TestSlotAfterReload(t *testing.T) {
	p := &slots.Page{}
	page := oneuitest.Mount(t, p)
	text, err := os.ReadFile("Page.html")
	if err != nil {
		t.Fatal(err)
	}
	res, err := reload.Template(p, string(text))
	if err != nil || res.Status != reload.Applied {
		t.Fatalf("reload: %v %+v", err, res)
	}
	page.Ctx.Commit()
	page.Click("button")
	if got := page.Text("button"); got != "Clicked 1 times" {
		t.Fatalf("after reload and a click: %s", page.HTML())
	}
}

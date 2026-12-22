package feed_test

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/examples/feed"
	"recursiveai.org/go/oneui/oneuitest"
)

var (
	button    = regexp.MustCompile(`<button[^>]*>x</button>`)
	classAttr = regexp.MustCompile(`class="([^"]*)"`)
)

// pill returns the pill's markup with its classes sorted: a class that was off
// and on again sits at the end of a live element's list.
func pill(t *testing.T, html string) string {
	t.Helper()
	s := button.FindString(html)
	if s == "" {
		t.Fatalf("no button in %s", html)
	}
	return classAttr.ReplaceAllStringFunc(s, func(a string) string {
		c := strings.Fields(classAttr.FindStringSubmatch(a)[1])
		slices.Sort(c)
		return `class="` + strings.Join(c, " ") + `"`
	})
}

// TestCallerNamesStayTheCallers changes both sides after the mount and compares
// the live element with a fresh render of the same state. It runs in both builds.
func TestCallerNamesStayTheCallers(t *testing.T) {
	f := &feed.Toolbar{Tone: "a", Hint: "h", Extra: "b", Num: 7}
	page := oneuitest.Mount(t, f)
	check := func(step, want string) {
		t.Helper()
		if err := page.Ctx.Commit(); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := oneui.RenderHTML(&b, f); err != nil {
			t.Fatal(err)
		}
		live, rendered := pill(t, page.HTML()), pill(t, b.String())
		if live != want || rendered != want {
			t.Fatalf("%s\nlive     %s\nrendered %s\nwant     %s", step, live, rendered, want)
		}
	}
	check("mount", `<button class="a b held pill" data-n="7" title="caller" style="padding: 1px">x</button>`)

	// The component's bindings of names the caller writes stay silent, also where the caller
	// writes nothing (a false disabled, an empty color).
	f.SetHint("other")
	f.SetN(1)
	f.SetBusy(true)
	check("component changes", `<button class="a active b held pill" data-n="7" title="caller" style="padding: 1px">x</button>`)
	f.SetOff(true)
	f.SetColor("blue")
	f.SetNum(8)
	check("caller changes", `<button class="a active b held pill" data-n="8" disabled="" title="caller" style="color: blue; padding: 1px">x</button>`)
	f.SetColor("")
	check("caller clears", `<button class="a active b held pill" data-n="8" disabled="" title="caller" style="padding: 1px">x</button>`)

	// A class both sides hold stays until both drop it: static, bound and toggled.
	f.SetTone("held wide")
	f.SetExtra("pill active")
	f.SetWide(true)
	check("shared", `<button class="active held pill wide" data-n="8" disabled="" title="caller" style="padding: 1px">x</button>`)
	f.SetTone("")
	f.SetN(0)
	check("component drops", `<button class="active held pill wide" data-n="8" disabled="" title="caller" style="padding: 1px">x</button>`)
	f.SetExtra("")
	check("caller drops", `<button class="held pill wide" data-n="8" disabled="" title="caller" style="padding: 1px">x</button>`)
	f.SetWide(false)
	check("toggle off", `<button class="held pill" data-n="8" disabled="" title="caller" style="padding: 1px">x</button>`)
}

// TestCallerBindings: a value or checked state the caller writes is not written
// by the component, which still hears the input.
func TestCallerBindings(t *testing.T) {
	f := &feed.Toolbar{Hint: "h", Query: "q", Agree: true}
	page := oneuitest.Mount(t, f)
	if html := page.HTML(); !strings.Contains(html, `type="checkbox" .checked="true"`) || !strings.Contains(html, `value="h"`) || !strings.Contains(html, `.value="q"`) {
		t.Fatalf("mounted %s", html)
	}
	page.Click("input[type=checkbox]")
	if f.Agree || !strings.Contains(page.HTML(), `.checked="false"`) {
		t.Fatalf("agree %v: %s", f.Agree, page.HTML())
	}
	f.SetAgree(true)
	if err := page.Ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.HTML(), `.checked="true"`) {
		t.Fatalf("%s", page.HTML())
	}
}

// TestUnsignedBindings: unsigned values above the signed range show and parse.
func TestUnsignedBindings(t *testing.T) {
	f := &feed.Toolbar{Size: math.MaxUint64 - 1, Port: 40000}
	page := oneuitest.Mount(t, f)
	if html := page.HTML(); !strings.Contains(html, `.value="18446744073709551614"`) || !strings.Contains(html, `.value="40000"`) {
		t.Fatalf("%s", html)
	}
	fill := func(sel, text string) {
		n, err := page.Doc.Query(sel)
		if err != nil {
			t.Fatal(err)
		}
		n.Input(text, false)
	}
	fill("#size", "18446744073709551615")
	fill("#port", "65535")
	if f.Size != math.MaxUint64 || f.Port != 65535 {
		t.Fatalf("size %d port %d", f.Size, f.Port)
	}
	fill("#port", "65536")
	fill("#port", "-1")
	if f.Port != 65535 {
		t.Fatalf("port %d", f.Port)
	}
}

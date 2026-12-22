//go:build !js

package browser_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/changeset"
)

func ExampleDecodeEvent() {
	msg := `{"type":"click","id":4,"target":5,"x":12.5,"y":3,"button":0,"buttons":1,"mods":2}`
	node, ev, err := browser.DecodeEvent([]byte(msg))
	fmt.Println(node, ev.Type, ev.Target, ev.ClientX, ev.Modifiers == changeset.ModControl, err)
	_, _, err = browser.DecodeEvent([]byte(`{"type":"click"}`))
	fmt.Println(errors.Is(err, browser.ErrBadEvent))
	// Output:
	// 4 click 5 12.5 true <nil>
	// true
}

func TestDecodeEvent(t *testing.T) {
	good := `{"type":"keydown","id":2,"target":2,"related":0,"key":"Enter","code":"Enter","repeat":true,"mods":9,"value":"v","checked":true}`
	node, ev, err := browser.DecodeEvent([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	want := changeset.Event{Type: "keydown", Target: 2, Key: "Enter", Code: "Enter", Repeat: true,
		Modifiers: changeset.ModShift | changeset.ModMeta, Value: "v", Checked: true}
	if node != 2 || ev != want {
		t.Errorf("got %d %+v, want 2 %+v", node, ev, want)
	}
	for name, msg := range map[string]string{
		"empty":         ``,
		"not json":      `click`,
		"no type":       `{"id":2}`,
		"no id":         `{"type":"click"}`,
		"id zero":       `{"type":"click","id":0}`,
		"id negative":   `{"type":"click","id":-1}`,
		"id too big":    `{"type":"click","id":4294967296}`,
		"mods":          `{"type":"click","id":2,"mods":16}`,
		"type too long": `{"type":"` + strings.Repeat("x", 65) + `","id":2}`,
		"wrong kind":    `{"type":"click","id":"2"}`,
		"huge":          `{"type":"input","id":2,"value":"` + strings.Repeat("x", browser.MaxEventBytes) + `"}`,
	} {
		_, _, err := browser.DecodeEvent([]byte(msg))
		if !errors.Is(err, browser.ErrBadEvent) {
			t.Errorf("%s: error %v, want ErrBadEvent", name, err)
		}
	}
}

// The script's tables must agree with the protocol package: kind numbers, and which fields each
// kind carries on the wire. A drift would corrupt every set.
func TestGlueMatchesProtocol(t *testing.T) {
	kinds := regexp.MustCompile(`(?s)const KIND = \{(.*?)\};`).FindStringSubmatch(browser.Glue())
	fields := regexp.MustCompile(`(?s)const FIELDS = \[(.*?)\];`).FindStringSubmatch(browser.Glue())
	if kinds == nil || fields == nil {
		t.Fatal("the script has no KIND or FIELDS table")
	}
	gotKind := map[string]int{}
	for _, m := range regexp.MustCompile(`(\w+): (\d+)`).FindAllStringSubmatch(kinds[1], -1) {
		var n int
		fmt.Sscan(m[2], &n)
		gotKind[m[1]] = n
	}
	var gotFields []string
	for _, m := range regexp.MustCompile(`'(\w*)'`).FindAllStringSubmatch(fields[1], -1) {
		gotFields = append(gotFields, m[1])
	}
	if len(gotKind) != len(gotFields) {
		t.Fatalf("%d kinds but %d field rows", len(gotKind), len(gotFields))
	}
	for k := changeset.Kind(0); k.Valid(); k++ {
		if gotKind[k.String()] != int(k) {
			t.Errorf("%s: script says %d, protocol says %d", k, gotKind[k.String()], int(k))
		}
		// AppendJSON writes exactly the fields a kind carries; the binary form writes them in this order.
		c := changeset.Change{Kind: k, Node: 1, Other: 2, Before: 3, Name: "n", Value: "v"}
		var m map[string]any
		if err := json.Unmarshal(c.AppendJSON(nil), &m); err != nil {
			t.Fatal(err)
		}
		var want string
		for _, f := range []struct{ key, code string }{{"node", "n"}, {"other", "o"}, {"before", "b"}, {"name", "s"}, {"value", "v"}} {
			if _, ok := m[f.key]; ok {
				want += f.code
			}
		}
		if int(k) < len(gotFields) && gotFields[k] != want {
			t.Errorf("%s: script reads fields %q, the protocol writes %q", k, gotFields[k], want)
		}
	}
}

func BenchmarkDecodeEvent(b *testing.B) {
	msg := []byte(`{"type":"click","id":14,"target":15,"related":0,"x":120.5,"y":33,"button":0,"buttons":1,"mods":0}`)
	if _, _, err := browser.DecodeEvent(msg); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		browser.DecodeEvent(msg)
	}
}

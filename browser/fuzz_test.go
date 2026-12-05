//go:build !js

package browser_test

import (
	"errors"
	"testing"

	"recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/changeset"
)

func FuzzDecodeEvent(f *testing.F) {
	f.Add([]byte(`{"type":"click","id":2,"target":3,"x":1,"y":2,"mods":3}`))
	f.Add([]byte(`{"type":"input","id":9,"value":"é","checked":true}`))
	f.Add([]byte(`{"type":"wheel","id":2,"dx":1e308,"dy":-1e308}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		node, ev, err := browser.DecodeEvent(data)
		if err != nil {
			if !errors.Is(err, browser.ErrBadEvent) {
				t.Fatalf("error %v does not wrap ErrBadEvent", err)
			}
			return
		}
		if node < changeset.Root || ev.Type == "" || ev.Modifiers > 15 {
			t.Fatalf("accepted %d %+v", node, ev)
		}
	})
}

package oneui_test

import (
	"errors"
	"math"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// A name only the window has is, on an element, the element's own event, and
// bubbles like any other.
func TestCustomElementMessageBubbles(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc)
	chat := built(ctx, "x-chat")
	heard := 0
	ctx.Batch(func() {
		b := ctx.CreateElement("button")
		ctx.Insert(chat.Node(), b, oneui.Append)
		ctx.AddListener(chat.Node(), "message", func(*oneui.Event) { heard++ })
	})
	if _, err := doc.Dispatch("button", changeset.Event{Type: "message"}); err != nil {
		t.Fatal(err)
	}
	if heard != 1 || changeset.BubblesNot("message") {
		t.Errorf("heard %d times", heard)
	}
}

func TestMediaRefusesNumbersThatAreNotFinite(t *testing.T) {
	ctx := oneui.New(dom.New())
	m := built(ctx, "video").Media()
	for name, set := range map[string]func(float64) error{
		"Seek": m.Seek, "FastSeek": m.FastSeek,
		"SetPlaybackRate": m.SetPlaybackRate, "SetDefaultPlaybackRate": m.SetDefaultPlaybackRate,
	} {
		for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			if err := set(v); !errors.Is(err, oneui.ErrInvalidArgument) {
				t.Errorf("%s(%v) = %v", name, v, err)
			}
		}
	}
	if s, err := m.State(); err != nil || s.CurrentTime != 0 || s.PlaybackRate != 1 {
		t.Errorf("state %+v, %v", s, err)
	}
}

//go:build !js

package browser

import (
	"math"
	"testing"
)

func FuzzDecodeMediaState(f *testing.F) {
	f.Add([]byte(`{"time":1,"duration":null,"volume":1,"rate":1,"defaultRate":1,"paused":true,"src":"a.mp4","buffered":[[0,1]]}`))
	f.Add([]byte(`{"buffered":[[0]]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, ok := decodeMediaState(data)
		if ok && len(s.Buffered) > maxItems {
			t.Fatalf("%d ranges", len(s.Buffered))
		}
	})
}

func TestDecodeMediaState(t *testing.T) {
	s, ok := decodeMediaState([]byte(`{"time":1.5,"duration":null,"paused":true,"buffered":[[0,2]]}`))
	if !ok || s.CurrentTime != 1.5 || !math.IsNaN(s.Duration) || !s.Paused || len(s.Buffered) != 1 || s.Buffered[0].End != 2 {
		t.Fatalf("%v %+v", ok, s)
	}
	if _, ok := decodeMediaState(nil); ok {
		t.Fatal("an empty answer is not a state")
	}
}

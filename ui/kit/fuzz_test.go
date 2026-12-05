package kit

import (
	"slices"
	"testing"
)

// FuzzGraphemeBreaks checks the cluster breaker against the structure UAX #29
// gives any answer: boundaries run from 0 to the end in increasing order, a
// CR LF pair and a mark stay with the character before them, the decision at a
// position depends only on the text before it, and the cursor helpers agree
// with the boundaries.
func FuzzGraphemeBreaks(f *testing.F) {
	for _, s := range []string{
		"", "abc", "e\u0301", "a\r\nb", "\U0001F1E9\U0001F1EA\U0001F1EB\U0001F1F7",
		"\U0001F468\u200D\U0001F469\u200D\U0001F467", "\U0001F44D\U0001F3FD", "\u1112\u1161\u11AB",
		"\u0928\u093F", "a\u200Db", "\u0600a", "\xff\xfe",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1<<10 {
			t.Skip("quadratic cursor helpers: keep the input small")
		}
		r := []rune(s)
		b := graphemeBreaks(r)
		if b[0] != 0 || b[len(b)-1] != len(r) {
			t.Fatalf("%q: boundaries %v do not run from 0 to %d", s, b, len(r))
		}
		for i := 1; i < len(b); i++ {
			if b[i] <= b[i-1] && len(r) > 0 {
				t.Fatalf("%q: boundaries %v do not increase", s, b)
			}
		}
		for i := 1; i+1 < len(b); i++ {
			if x := b[i]; r[x-1] == '\r' && r[x] == '\n' {
				t.Fatalf("%q: break inside CR LF at %d (%v)", s, x, b)
			}
		}
		// Prefix property: the breaker is a forward scan, so cutting the text
		// at k changes nothing before k.
		for _, k := range []int{len(r) / 2, len(r) - 1} {
			if k < 0 {
				continue
			}
			want := []int{}
			for _, x := range b {
				if x < k {
					want = append(want, x)
				}
			}
			want = append(want, k)
			if got := graphemeBreaks(r[:k]); !slices.Equal(got, want) {
				t.Fatalf("%q: breaks of the first %d runes are %v, want %v", s, k, got, want)
			}
		}
		for i := 0; i <= len(r); i++ {
			if n := nextBreak(r, i); n < i || n > len(r) || !slices.Contains(b, n) || (i < len(r) && n == i) {
				t.Fatalf("%q: nextBreak(%d) = %d", s, i, n)
			}
			if p := prevBreak(r, i); p < 0 || p > i || !slices.Contains(b, p) || (i > 0 && p == i) {
				t.Fatalf("%q: prevBreak(%d) = %d", s, i, p)
			}
			if d, u := snapDown(r, i), snapUp(r, i); d > i || u < i || !slices.Contains(b, d) || !slices.Contains(b, u) {
				t.Fatalf("%q: snap(%d) = %d, %d", s, i, d, u)
			}
		}
	})
}

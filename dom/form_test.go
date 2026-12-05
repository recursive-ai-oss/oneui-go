package dom

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui/changeset"
)

// formPage builds <form id=f> listening for submit, lets build add its
// content, and returns the page with the recorder that sees every event.
func formPage(t *testing.T, build func(b *builder, form changeset.NodeID)) (*builder, *recorder) {
	t.Helper()
	b := newBuilder(t)
	rec := &recorder{}
	b.d.SetDispatcher(rec)
	f := b.el(1, "form", "id", "f")
	b.listen(f, "submit")
	build(b, f)
	b.flush()
	return b, rec
}

func count(r *recorder, typ string) int {
	n := 0
	for _, l := range r.log {
		if strings.HasPrefix(l, typ+"@") {
			n++
		}
	}
	return n
}

// The reported case: a click on a submit button inside a form submits it
// (HTML 4.10.6), and buttons that are not submit buttons, or are disabled,
// do not.
func TestSubmitButtonClickSubmits(t *testing.T) {
	for _, tc := range []struct {
		name, tag string
		attrs     []string
		want      int
	}{
		{"no type", "button", nil, 1},
		{"type SUBMIT", "button", []string{"type", "SUBMIT"}, 1},
		{"unknown type", "button", []string{"type", "bogus"}, 1},
		{"type button", "button", []string{"type", "button"}, 0},
		{"type reset", "button", []string{"type", "reset"}, 0},
		{"input submit", "input", []string{"type", "submit"}, 1},
		{"input image", "input", []string{"type", "image"}, 1},
		{"input button", "input", []string{"type", "button"}, 0},
		{"disabled", "button", []string{"disabled", ""}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, rec := formPage(t, func(b *builder, f changeset.NodeID) {
				b.el(f, tc.tag, append([]string{"id", "b"}, tc.attrs...)...)
			})
			if err := b.d.Click("#b"); err != nil {
				t.Fatal(err)
			}
			if got := count(rec, "submit"); got != tc.want {
				t.Fatalf("submit events = %d, want %d (log %v)", got, tc.want, rec.log)
			}
		})
	}
}

// The form attribute chooses the owner (4.10.18.3), and required blocks
// submission unless formnovalidate or novalidate say otherwise (4.10.21.3).
func TestSubmitOwnerAndValidation(t *testing.T) {
	b, rec := formPage(t, func(b *builder, f changeset.NodeID) {
		r := b.el(f, "input", "id", "r", "required", "")
		b.listen(r, "invalid")
		b.el(f, "button", "id", "b")
		b.el(f, "button", "id", "nv", "formnovalidate", "")
		b.el(1, "button", "id", "out", "form", "f")
		b.el(1, "button", "id", "none", "form", "nothing")
	})
	click := func(sel string) {
		t.Helper()
		if err := b.d.Click(sel); err != nil {
			t.Fatal(err)
		}
	}
	click("#b")
	if count(rec, "submit") != 0 || count(rec, "invalid") != 1 {
		t.Fatalf("empty required field must block: %v", rec.log)
	}
	click("#nv")
	click("#none")
	if count(rec, "submit") != 1 {
		t.Fatalf("formnovalidate submits, a detached button does not: %v", rec.log)
	}
	if err := b.d.Input("#r", "x", false); err != nil {
		t.Fatal(err)
	}
	click("#out")
	if count(rec, "submit") != 2 {
		t.Fatalf("button outside the form owned through form=: %v", rec.log)
	}
}

// Enter in a text field submits implicitly (4.10.21.2): through the default
// button's click, or directly when the form has one blocking field.
func TestImplicitSubmission(t *testing.T) {
	b, rec := formPage(t, func(b *builder, f changeset.NodeID) {
		b.el(f, "input", "id", "t")
	})
	if err := b.d.PressOn("#t", "Enter", 0); err != nil {
		t.Fatal(err)
	}
	if count(rec, "submit") != 1 || count(rec, "click") != 0 {
		t.Fatalf("lone field: %v", rec.log)
	}

	b, rec = formPage(t, func(b *builder, f changeset.NodeID) {
		b.el(f, "input", "id", "t")
		b.el(f, "input", "id", "u")
	})
	_ = b.d.PressOn("#t", "Enter", 0)
	if count(rec, "submit") != 0 {
		t.Fatalf("two fields and no button must not submit: %v", rec.log)
	}

	b, rec = formPage(t, func(b *builder, f changeset.NodeID) {
		b.el(f, "input", "id", "t")
		b.el(f, "input", "id", "u")
		d := b.el(f, "button", "id", "d")
		b.listen(d, "click")
	})
	_ = b.d.PressOn("#t", "Enter", 0)
	if count(rec, "submit") != 1 || count(rec, "click") != 1 {
		t.Fatalf("default button is clicked and submits: %v", rec.log)
	}
}

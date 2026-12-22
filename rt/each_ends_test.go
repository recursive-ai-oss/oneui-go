package rt_test

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// Rows that keep their place at either end of a list are not touched, and a
// key that appears at an end and again in the changed stretch is refused.
func TestEachMatchesRowsFromBothEnds(t *testing.T) {
	var reads int
	var refused error
	c, ctx, d := mountLines(t, 6, func(i int) sameLine { return sameLine{ID: i, Text: string(rune('a' + i))} },
		func(i sameLine) int { return i.ID }, func(i sameLine) string { reads++; return i.Text })
	commit := func() changeset.ChangeSet {
		t.Helper()
		d.ClearCommits()
		reads = 0
		c.Invalidate(0)
		if refused = ctx.Commit(); refused != nil && !errors.Is(refused, oneui.ErrDuplicateKey) {
			t.Fatal(refused)
		}
		if sets := d.Commits(); len(sets) == 1 {
			return sets[0]
		}
		return changeset.ChangeSet{}
	}
	line := func(id int, s string) sameLine { return sameLine{ID: id, Text: s} }
	// Insert in the middle: the new row is created and no other is moved.
	c.Items = []sameLine{c.Items[0], c.Items[1], line(9, "z"), c.Items[2], c.Items[3], c.Items[4], c.Items[5]}
	for _, ch := range commit().Changes {
		if ch.Kind == changeset.Move || ch.Kind == changeset.Remove {
			t.Errorf("an insert moved or removed: %v", ch)
		}
	}
	if got := texts(d); got != "a/x,b/x,z/x,c/x,d/x,e/x,f/x" {
		t.Fatalf("after the insert %q", got)
	}
	// Swap two rows in the middle.
	c.Items[2], c.Items[4] = c.Items[4], c.Items[2]
	commit()
	if got := texts(d); got != "a/x,b/x,d/x,c/x,z/x,e/x,f/x" {
		t.Fatalf("after the swap %q", got)
	}
	// A new key in the middle that an end already has.
	before := texts(d)
	c.Items = append([]sameLine{c.Items[0], line(5, "dup")}, c.Items[1:]...)
	commit()
	if refused == nil || !strings.Contains(refused.Error(), "rows 1 and 7") {
		t.Fatalf("err = %v", refused)
	}
	if texts(d) != before {
		t.Fatalf("a refused list changed the document: %q", texts(d))
	}
}

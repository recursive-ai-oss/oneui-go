package oneuitest_test

import (
	"fmt"
	"testing"

	"recursiveai.org/go/oneui/examples/counter"
	"recursiveai.org/go/oneui/oneuitest"
)

// A component test: mount, act, read.
func ExampleMount() {
	t := &testing.T{} // in a real test, the *testing.T you are given
	page := oneuitest.Mount(t, &counter.Counter{})
	page.Click("button")
	page.Click("button")
	fmt.Println(page.Text("button"))
	// Output: Clicked 2 times
}

func TestMountedCounter(t *testing.T) {
	page := oneuitest.Mount(t, &counter.Counter{})
	page.Type("input", "Ada")
	if got := page.Text("p"); got != "Ada" {
		t.Fatalf("p = %q", got)
	}
	page.Click("button")
	if got := page.Text("i"); got != "few" {
		t.Fatalf("i = %q", got)
	}
}

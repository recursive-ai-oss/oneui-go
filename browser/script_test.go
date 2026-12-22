package browser

import (
	"fmt"
	"strings"
	"testing"
)

// The host refuses a script older than the one it was built with, so the two
// numbers move together.
func TestScriptVersion(t *testing.T) {
	if !strings.Contains(Glue(), fmt.Sprintf("const SCRIPT_VERSION = %d;", scriptVersion)) {
		t.Fatalf("oneui-browser.js is not version %d", scriptVersion)
	}
}

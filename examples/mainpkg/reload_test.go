//go:build oneui_reload

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A component of package main reloads when the program runs as a binary: reflect then reports the
// package path as "main", not the import path the generated code registers under. (go test names
// the package by its import path, so the check has to run the program itself.)
func TestReloadInPackageMain(t *testing.T) {
	bin := t.TempDir() + "/mainpkg"
	if out, err := exec.Command("go", "build", "-tags", "oneui_reload", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "reload")
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	got := string(out)
	if err != nil || strings.Contains(got, "not registered") || !strings.Contains(got, "Hello world") || !strings.Contains(got, "Hi world") {
		t.Fatalf("run: %v\n%s", err, got)
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const goSrc = "package p\n\nimport \"recursiveai.org/go/oneui\"\n\ntype A struct {\n\toneui.Base\n\tN int `oneui:\"state\"`\n}\n"

// Every problem is reported as file:line:col: the OUI id and message for a
// template, the message alone for a Go syntax error; exit status 1.
func TestRunReportsPositions(t *testing.T) {
	pos := regexp.MustCompile(`^\S+:\d+:\d+: `)
	dir := t.TempDir()
	write(t, dir, "a.go", goSrc)
	write(t, dir, "A.html", "<p>{Missing}</p>")
	var out, errb bytes.Buffer
	if code := run([]string{"generate", "-dir", dir}, &out, &errb); code != 1 {
		t.Fatalf("exit %d, want 1: %s", code, errb.String())
	}
	if !pos.MatchString(errb.String()) || !strings.Contains(errb.String(), "OUI0031") {
		t.Fatalf("diagnostic %q", errb.String())
	}

	write(t, dir, "a.go", "package p\n\nfunc (\n")
	errb.Reset()
	if code := run([]string{"generate", "-dir", dir}, &out, &errb); code != 1 {
		t.Fatalf("exit %d, want 1: %s", code, errb.String())
	}
	if !pos.MatchString(errb.String()) || strings.Contains(errb.String(), "oneui:") {
		t.Fatalf("Go syntax error %q is not file:line:col: message", errb.String())
	}
}

func TestRunUsageAndSuccess(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(nil, &out, &errb); code != 2 {
		t.Fatalf("no command: exit %d, want 2", code)
	}
	dir := t.TempDir()
	write(t, dir, "a.go", goSrc)
	write(t, dir, "A.html", "<p>{N}</p>")
	if code := run([]string{"generate", "-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, f := range []string{"A_oneui.go", "A_build_oneui.go", "reload_oneui.go"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
}

func TestUnpaired(t *testing.T) {
	got := unpaired(map[string]string{"Comp.html": "", "Countr.html": "", "index.html": "", "use0/Lib.html": "", "a.go": ""},
		map[string][]byte{"Comp_oneui.go": []byte("x")})
	if len(got) != 1 || got[0] != "Countr.html" {
		t.Fatalf("got %q", got)
	}
}

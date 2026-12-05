// Command oneui compiles component templates into Go.
//
//	oneui generate [-dir DIR] [-use IMPORT[=DIR]]... [-runtime IMPORT]
//
// generate reads the Go files, templates (*.html) and stylesheets (*.css) in
// DIR (default: the current directory, which is where go:generate runs),
// checks them and writes, for each component with a template,
// Name_oneui.go (the state setters and the shape) and Name_build_oneui.go (the
// node creation and update code), plus reload_oneui.go (the registration for
// template reload in debug builds) once per package. Files it wrote earlier
// that are no longer produced are removed; files that did not change are not
// rewritten. The output is deterministic.
//
// Add it to a source file of the package as
//
//	//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate
//
// or install the command and write //go:generate oneui generate.
//
// Flags:
//
//	-dir DIR      the package directory (default ".")
//	-use IMPORT[=DIR]
//	              a package whose components the templates may use by tag name;
//	              repeatable. DIR defaults to the package's place inside the
//	              module found by walking up to go.mod.
//	-runtime IMPORT
//	              the module the generated code imports (default
//	              recursiveai.org/go/oneui), for programs that vendor it
//	              under another path.
//
// Diagnostics go to standard error as file:line:col: OUIxxxx: message, one per
// problem and all of them in one run; a Go syntax error in a source file is
// reported as file:line:col: message. Nothing is written when there is any.
//
// Exit status: 0 on success, 1 when a diagnostic or an I/O error stopped the
// run, 2 for a usage error (an unknown command, a bad flag, a -use that needs
// a directory).
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"recursiveai.org/go/oneui/gen"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type useFlags []string

func (u *useFlags) String() string     { return strings.Join(*u, ",") }
func (u *useFlags) Set(s string) error { *u = append(*u, s); return nil }

const generatedMark = gen.GeneratedMark

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "generate" {
		fmt.Fprintln(stderr, "usage: oneui generate [-dir DIR] [-use IMPORT[=DIR]]...")
		return 2
	}
	fl := flag.NewFlagSet("generate", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("dir", ".", "directory of the package to generate")
	var uses useFlags
	fl.Var(&uses, "use", "import path (and optionally =directory) of a package whose components templates may use; repeatable")
	runtime := fl.String("runtime", "", "import path of the runtime the generated code calls (default recursiveai.org/go/oneui)")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintln(stderr, "oneui:", err)
		return 1
	}
	root, modPath := findModule(abs)
	in := gen.Input{Files: map[string]string{}, RuntimeImport: *runtime}
	if root != "" {
		rel, _ := filepath.Rel(root, abs)
		in.ImportPath = joinImport(modPath, filepath.ToSlash(rel))
	}
	if err := readDir(in.Files, abs, ""); err != nil {
		fmt.Fprintln(stderr, "oneui:", err)
		return 1
	}
	for i, u := range uses {
		imp, ldir, _ := strings.Cut(u, "=")
		if ldir == "" {
			if root == "" || !strings.HasPrefix(imp, modPath) {
				fmt.Fprintf(stderr, "oneui: -use %s: give the directory as -use %s=DIR\n", imp, imp)
				return 2
			}
			ldir = filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(imp, modPath), "/")))
		}
		key := fmt.Sprintf("use%d", i)
		if err := readDir(in.Files, ldir, key); err != nil {
			fmt.Fprintln(stderr, "oneui:", err)
			return 1
		}
		in.Libraries = append(in.Libraries, gen.Library{Dir: key, ImportPath: imp})
	}
	res, err := gen.Generate(in)
	if err != nil {
		var d *gen.Diagnostic
		if errors.As(err, &d) {
			d.File = filepath.Join(*dir, d.File)
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, d := range res.Diagnostics {
		d.File = filepath.Join(*dir, d.File)
		fmt.Fprintln(stderr, d.Error())
	}
	if res.HasErrors() {
		return 1
	}
	if err := writeOutputs(abs, res.Files); err != nil {
		fmt.Fprintln(stderr, "oneui:", err)
		return 1
	}
	return 0
}

// readDir loads the files of one directory (not its subdirectories) into files under prefix.
func readDir(files map[string]string, dir, prefix string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !(strings.HasSuffix(n, ".go") || strings.HasSuffix(n, ".html") || strings.HasSuffix(n, ".css")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		if strings.HasSuffix(n, ".go") && bytes.HasPrefix(b, []byte(generatedMark)) {
			continue // our own earlier output
		}
		key := n
		if prefix != "" {
			key = prefix + "/" + n
		}
		files[key] = string(b)
	}
	return nil
}

// writeOutputs writes the generated files and removes earlier ones that are no longer produced.
func writeOutputs(dir string, out map[string][]byte) error {
	names := make([]string, 0, len(out))
	for n := range out {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := filepath.Join(dir, n)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, out[n]) {
			continue // keep the file time: nothing changed
		}
		if err := os.WriteFile(p, out[n], 0o644); err != nil {
			return err
		}
	}
	return fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." {
			return fs.SkipDir
		}
		if _, keep := out[p]; keep || !strings.HasSuffix(p, "_oneui.go") {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err == nil && bytes.HasPrefix(b, []byte(generatedMark)) {
			return os.Remove(filepath.Join(dir, p))
		}
		return nil
	})
}

// findModule walks up from dir to the nearest go.mod and returns its directory and module path.
func findModule(dir string) (root, path string) {
	for d := dir; ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
					return d, strings.Trim(strings.TrimSpace(rest), `"`)
				}
			}
			return d, ""
		}
		if filepath.Dir(d) == d {
			return "", ""
		}
	}
}

func joinImport(mod, rel string) string {
	if rel == "." || rel == "" {
		return mod
	}
	return mod + "/" + rel
}

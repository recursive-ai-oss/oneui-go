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
// Packages of the module whose structs a component struct or method names
// (a field Blocks []md.Block) are read for their types, with their own
// imports, so templates can use their exported fields and methods. -use is for
// packages whose components the templates use as tags.
//
// Diagnostics go to standard error as file:line:col: OUIxxxx: message, one per
// problem and all of them in one run; a Go syntax error in a source file is
// reported as file:line:col: message. Nothing is written when there is any.
// A warning (OUI0084) is printed as warning: file:line:col: OUI0084: message
// and does not stop the run.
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
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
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
		fmt.Fprintln(stderr, "usage: oneui generate [-strict] [-strict-templates] [-dir DIR] [-use IMPORT[=DIR]]...")
		return 2
	}
	fl := flag.NewFlagSet("generate", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("dir", ".", "directory of the package to generate")
	var uses useFlags
	fl.Var(&uses, "use", "import path (and optionally =directory) of a package whose components templates may use; repeatable")
	strict := fl.Bool("strict", false, "fail on the warnings for constructs that earlier versions accepted")
	strictTemplates := fl.Bool("strict-templates", false, "fail on an .html file that has no component of its name")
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
	in := gen.Input{Files: map[string]string{}, RuntimeImport: *runtime, Strict: *strict, StrictTemplates: *strictTemplates}
	if root != "" {
		rel, _ := filepath.Rel(root, abs)
		in.ImportPath = joinImport(modPath, filepath.ToSlash(rel))
	}
	if err := readDir(in.Files, abs, ""); err != nil {
		fmt.Fprintln(stderr, "oneui:", err)
		return 1
	}
	// Packages of the module that the component package (or a -use package) imports are loaded
	// for their types, so a field may be a []md.Block declared elsewhere in the module.
	have := map[string]bool{"recursiveai.org/go/oneui": true} // the runtime is never a source of types
	if *runtime != "" {
		have[*runtime] = true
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
		have[imp] = true
		if root != "" && modPath != "" {
			if err := addTypeLibs(&in, have, root, modPath, ldir); err != nil {
				fmt.Fprintln(stderr, "oneui:", err)
				return 1
			}
		}
		key := fmt.Sprintf("use%d", i)
		if err := readDir(in.Files, ldir, key); err != nil {
			fmt.Fprintln(stderr, "oneui:", err)
			return 1
		}
		in.Libraries = append(in.Libraries, gen.Library{Dir: key, ImportPath: imp})
	}
	if root != "" && modPath != "" {
		if err := addTypeLibs(&in, have, root, modPath, abs); err != nil {
			fmt.Fprintln(stderr, "oneui:", err)
			return 1
		}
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
	for _, d := range res.Warnings {
		d.File = filepath.Join(*dir, d.File)
		fmt.Fprintln(stderr, "warning: "+d.Error())
	}
	if res.HasErrors() {
		return 1
	}
	if err := writeOutputs(abs, res.Files); err != nil {
		fmt.Fprintln(stderr, "oneui:", err)
		return 1
	}
	for _, name := range unpaired(in.Files, res.Files) {
		fmt.Fprintf(stderr, "note: %s has no component of its name, so it is not a template\n", filepath.Join(*dir, name))
	}
	return 0
}

// unpaired returns the .html files of the package that are named like a
// component, with a capital letter, and generated nothing: perhaps a misspelt
// name. It is only worth a note, since plain HTML files may sit in a package.
func unpaired(files map[string]string, out map[string][]byte) []string {
	var names []string
	for f := range files {
		base, ok := strings.CutSuffix(f, ".html")
		if ok && !strings.Contains(f, "/") && base != "" && base[0] >= 'A' && base[0] <= 'Z' && out[base+"_oneui.go"] == nil {
			names = append(names, f)
		}
	}
	slices.Sort(names)
	return names
}

// maxTypeLibs bounds how many imported packages one run loads.
const maxTypeLibs = 256

// addTypeLibs adds, dependencies first, every package of the module that the Go files in dir import,
// directly or through each other, as a types-only library. Packages already in have are skipped.
func addTypeLibs(in *gen.Input, have map[string]bool, root, modPath, dir string) error {
	imports, err := goImports(dir)
	if err != nil {
		return err
	}
	for _, imp := range imports {
		if have[imp] || !(imp == modPath || strings.HasPrefix(imp, modPath+"/")) {
			continue
		}
		have[imp] = true
		if len(have) > maxTypeLibs {
			return fmt.Errorf("more than %d imported packages in the module; name the ones the templates need with -use", maxTypeLibs)
		}
		ldir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(imp, modPath), "/")))
		if st, err := os.Stat(ldir); err != nil || !st.IsDir() {
			continue
		}
		if err := addTypeLibs(in, have, root, modPath, ldir); err != nil {
			return err
		}
		key := fmt.Sprintf("imp%d", len(in.Libraries))
		if err := readDir(in.Files, ldir, key); err != nil {
			return err
		}
		in.Libraries = append(in.Libraries, gen.Library{Dir: key, ImportPath: imp, TypesOnly: true})
	}
	return nil
}

// goImports lists the import paths of the non-test Go files of dir whose package name appears in
// a type of a declaration (a struct field, a method's parameter or result): the packages a
// template may need types from. The result is sorted and has no duplicates.
func goImports(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			continue // a syntax error is reported by the generator, with its position
		}
		used := map[string]bool{}
		note := func(n ast.Node) {
			ast.Inspect(n, func(x ast.Node) bool {
				if sel, ok := x.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok {
						used[id.Name] = true
					}
				}
				return true
			})
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				if d.Tok == token.TYPE {
					note(d)
				}
			case *ast.FuncDecl:
				note(d.Type)
				if d.Recv != nil {
					note(d.Recv)
				}
			}
		}
		for _, im := range f.Imports {
			p, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				continue
			}
			name := path.Base(p)
			if im.Name != nil {
				name = im.Name.Name
			}
			if used[name] {
				set[p] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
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

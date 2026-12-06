package compiler

import (
	"fmt"
	"go/ast"
	"path"
	"sort"
	"strconv"
	"strings"
)

// emitReload writes reload_oneui.go: the file a program built with the oneui_reload tag uses
// instead of the compiled builders. It carries the package's sources, so that a reloaded template
// can be checked against the same Go declarations, and hands each component's Build and Update to
// the reload package, which interprets the checked template.
func (g *generator) emitReload(comps []*Component) ([]byte, error) {
	main := g.main
	e := &emitter{g: g, c: comps[0], pt: g.tpl[comps[0]], imports: map[string]string{}, pkgs: map[string]string{}}
	rtp := e.rtPath()
	e.imports["embed"] = ""
	e.imports[rtp] = ""
	e.imports[rtp+"/rt/reload"] = ""

	var files []string
	for f := range g.in.Files {
		if path.Dir(f) != dirKey(main.Dir) {
			continue
		}
		base := path.Base(f)
		switch {
		case strings.HasSuffix(base, "_test.go"), strings.HasSuffix(base, "_oneui.go"):
		case strings.HasSuffix(base, ".go"), strings.HasSuffix(base, ".html"), strings.HasSuffix(base, ".css"):
			files = append(files, base)
		}
	}
	sort.Strings(files)
	e.w("// The package's own sources, for checking a reloaded template.\n")
	e.w("//\n//go:embed %s\nvar oneuiReloadFiles embed.FS\n\n", strings.Join(files, " "))

	var names []string
	for n := range main.Comps {
		names = append(names, n)
	}
	sort.Strings(names)
	var consts []string
	for n, t := range main.Consts {
		if t == nil || t.Kind == KInvalid {
			continue
		}
		consts = append(consts, n)
	}
	sort.Strings(consts)

	e.w("func init() {\n\treload.Register(reload.Package{\n")
	e.w("\t\tImportPath: %q,\n\t\tFiles: oneuiReloadFiles,\n", g.in.ImportPath)
	var libs, types []Library
	for _, l := range g.in.Libraries {
		if l.TypesOnly {
			types = append(types, l)
		} else {
			libs = append(libs, l)
		}
	}
	if len(libs) > 0 {
		e.w("\t\tLibraries: []string{")
		for i, l := range libs {
			if i > 0 {
				e.w(", ")
			}
			e.w("%q", l.ImportPath)
		}
		e.w("},\n")
	}
	if len(types) > 0 {
		e.w("\t\tTypeSources: []reload.TypeSource{\n")
		for _, l := range types {
			var names []string
			for f := range g.in.Files {
				base := path.Base(f)
				if path.Dir(f) == dirKey(l.Dir) && strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go") && !strings.HasSuffix(base, "_oneui.go") {
					names = append(names, base)
				}
			}
			sort.Strings(names)
			e.w("\t\t\t{ImportPath: %q, Files: map[string]string{\n", l.ImportPath)
			for _, n := range names {
				e.w("\t\t\t\t%q: %s,\n", n, strconv.Quote(g.in.Files[path.Join(l.Dir, n)]))
			}
			e.w("\t\t\t}},\n")
		}
		e.w("\t\t},\n")
	}
	e.w("\t\tComponents: map[string]func() oneui.Component{\n")
	for _, n := range names {
		if main.Comps[n].Ctor {
			e.w("\t\t\t%q: func() oneui.Component { return New%s() },\n", n, n)
		} else {
			e.w("\t\t\t%q: func() oneui.Component { return &%s{} },\n", n, n)
		}
	}
	e.w("\t\t},\n")
	if len(consts) > 0 {
		e.w("\t\tConsts: map[string]any{\n")
		for _, n := range consts {
			e.w("\t\t\t%q: %s,\n", n, n)
		}
		e.w("\t\t},\n")
	}
	e.w("\t\tMethods: map[string]any{\n")
	for _, n := range names {
		var ms []string
		for m := range main.Comps[n].Methods {
			if !ast.IsExported(m) {
				ms = append(ms, m)
			}
		}
		sort.Strings(ms)
		for _, m := range ms {
			e.w("\t\t\t%q: (*%s).%s,\n", n+"."+m, n, m)
		}
	}
	e.w("\t\t},\n")
	e.w("\t})\n}\n")
	for _, c := range comps {
		e.w("\n// Build creates the nodes of %s from its template, which can be reloaded.\n", c.Name)
		e.w("func (c *%s) Build(parent, before oneui.NodeID) { reload.Build(c, %q, parent, before) }\n", c.Name, c.Name)
		e.w("\n// Update brings the nodes bound to the state in dirty up to date.\n")
		e.w("func (c *%s) Update(dirty uint64) { reload.Update(c, dirty) }\n", c.Name)
	}
	src, err := e.finish("oneui_reload", main.Name)
	if err != nil {
		return nil, fmt.Errorf("oneui: reload: %w", err)
	}
	return src, nil
}

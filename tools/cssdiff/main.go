// Command cssdiff compares the value check of the generator with the renderer's
// own on every declaration of the stylesheets below the directories given, and
// on probe values for every property. It fails on a declaration the renderer
// accepts and the generator would warn about.
//
//	go run . [dir or .css file]...
//
// Run it when the renderer or the value definitions are updated.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"recursiveai.org/go/onehtml/css"
	"recursiveai.org/go/oneui/template"
)

// probes are tried on every property: what the renderer accepts of them the
// generator has to accept too.
var probes = []string{
	"auto", "none", "normal", "0", "1", "-1", "2", "1.5", "100", "10px", "-10px", "1em", "2rem", "50%", "-50%", "90deg", "1s", "200ms",
	"1fr", "calc(1px + 2px)", "red", "transparent", "currentColor", "#fff", "#ff000080", "rgb(0, 0, 0)", "hsl(0 50% 50%)",
	"url(a.png)", "linear-gradient(red, blue)", "\"x\"", "a", "--a", "solid", "1px solid red", "bold", "italic", "center",
	"left", "right", "top", "bottom", "start", "end", "flex-start", "space-between", "baseline", "stretch", "hidden",
	"visible", "scroll", "clip", "cover", "contain", "repeat", "no-repeat", "border-box", "content-box", "padding-box",
	"min-content", "max-content", "fit-content", "fit-content(10px)", "ease", "linear", "infinite", "all", "both",
	"row", "column", "wrap", "nowrap", "block", "inline", "flex", "grid", "table", "absolute", "fixed", "sticky", "pointer",
	"text", "balance", "pretty", "ellipsis", "uppercase", "underline", "disc", "decimal", "inside", "outside", "thin",
	"medium", "thick", "large", "smaller", "serif", "system-ui", "Arial, sans-serif", "0 0", "1px 2px", "1px 2px 3px 4px",
	"0 auto", "10px 50%", "1 / 2", "span 2", "16 / 9", "0 1px 2px rgba(0,0,0,.5)", "translate(1px, 2px)", "rotate(10deg)",
	"blur(2px)", "opacity 1s ease", "spin 1s linear", "repeat(2, 1fr)", "minmax(10px, 1fr)", "first baseline",
	"safe center", "thin red", "reverse", "portrait", "inherit", "rect(0, 0, 0, 0)", "inset(1px)", "circle(50%)",
}

// applies reports whether the renderer takes the declaration and, for a
// shorthand it expands, every longhand it expands to.
func applies(name, value string) bool {
	if !css.ValidDeclaration(name, value) {
		return false
	}
	longhands, status := css.ExpandShorthand(name, value)
	if status == css.ExpandInvalid {
		return false
	}
	if status != css.ExpandDone {
		return true
	}
	for _, l := range longhands {
		if !css.ValidDeclaration(l.Name, l.Value) {
			return false
		}
	}
	return true
}

// unchecks reports whether the renderer takes a nonsense value the
// specification rules out for the property: it has no check of its own to
// disagree with, so the specification decides.
func unchecks(name string) bool {
	for _, junk := range []string{"zzjunk", "7qq"} {
		if applies(name, junk) {
			if id, _ := template.CheckValue(name, junk); id != "" {
				return true
			}
		}
	}
	return false
}

func main() {
	flag.Parse()
	seen := map[[2]string]bool{}
	for p := range css.Properties() {
		for _, v := range probes {
			seen[[2]string{p.Name, v}] = true
		}
	}
	for _, root := range flag.Args() {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".css") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sheet, _ := template.ParseCSS(string(src))
			var walk func(rs []*template.Rule)
			walk = func(rs []*template.Rule) {
				for _, r := range rs {
					if r.At != "font-face" && r.At != "property" && r.At != "counter-style" {
						for _, d := range r.Decls {
							seen[[2]string{strings.ToLower(d.Name), d.Value}] = true
						}
					}
					walk(r.Rules)
				}
			}
			walk(sheet.Rules)
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "cssdiff:", err)
			os.Exit(2)
		}
	}
	var bad []string
	unchecked := map[string]bool{}
	checked, same := 0, 0
	for d := range seen {
		if id, _ := template.CheckDecl(d[0], d[1]); id == "OUI0101" {
			continue
		}
		if unchecks(d[0]) {
			unchecked[d[0]] = true
			continue
		}
		checked++
		id, _ := template.CheckValue(d[0], d[1])
		engine := applies(d[0], d[1])
		if engine == (id == "") {
			same++
		} else if engine {
			bad = append(bad, d[0]+": "+d[1])
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		fmt.Println(b)
	}
	fmt.Printf("%d properties the renderer does not check: %s\n", len(unchecked), strings.Join(slices.Sorted(maps.Keys(unchecked)), " "))
	fmt.Printf("%d declarations, %d the same answer, %d the renderer accepts and the generator rejects\n", checked, same, len(bad))
	if len(bad) > 0 {
		os.Exit(1)
	}
}

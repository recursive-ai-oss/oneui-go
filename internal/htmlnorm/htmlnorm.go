// Package htmlnorm maps the reference document's serialisation to what RenderHTML writes, for the
// tests that compare the two.
//
// The document writes a bound DOM property of a two-way binding as an attribute named .value or
// .checked, which no browser reads. RenderHTML writes the HTML attribute with the same meaning, so
// the comparison first rewrites the document's markup: ` .value="v"` becomes ` value="v"`, a true
// ` .checked="true"` becomes ` checked`, ` .checked="false"` is dropped, and the .value of a textarea
// becomes its content (unescaped and escaped again for character data). The .value of a select has
// no attribute counterpart and is dropped.
package htmlnorm

import (
	"html"
	"regexp"
	"strings"
)

const tag = `(?:[^">]|"[^"]*")*`

var (
	textarea = regexp.MustCompile(`<textarea(` + tag + `) \.value="([^"]*)"(` + tag + `)>`)
	selectEl = regexp.MustCompile(`(<select` + tag + `) \.value="[^"]*"`)
	checked  = regexp.MustCompile(` \.checked="(true|false)"`)
	value    = regexp.MustCompile(` \.value="`)
)

// Doc rewrites the document's markup (dom.Document.HTML) into the form RenderHTML writes.
func Doc(doc string) string {
	doc = textarea.ReplaceAllStringFunc(doc, func(m string) string {
		g := textarea.FindStringSubmatch(m)
		v := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(html.UnescapeString(g[2]))
		return "<textarea" + g[1] + g[3] + ">" + v
	})
	doc = selectEl.ReplaceAllString(doc, "$1")
	doc = checked.ReplaceAllStringFunc(doc, func(m string) string {
		if strings.Contains(m, "true") {
			return " checked"
		}
		return ""
	})
	return value.ReplaceAllString(doc, ` value="`)
}

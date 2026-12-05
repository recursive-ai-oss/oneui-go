package bench

import (
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// Normalize parses markup and returns the canonical form of its first <ul>:
// attributes sorted, class tokens sorted, runs of whitespace in text
// collapsed and whitespace-only text that contains a line break (indentation
// between elements) dropped. Two implementations that
// produce the same document tree produce the same string, whatever their
// serialisation (attribute order, quoting, entity choices, indentation).
func Normalize(markup string) (string, error) {
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return "", err
	}
	ul := find(doc, "ul")
	if ul == nil {
		return "", errNoList
	}
	var b strings.Builder
	write(&b, ul)
	return b.String(), nil
}

type benchError string

func (e benchError) Error() string { return string(e) }

const errNoList = benchError("no <ul> in the markup")

func find(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := find(c, tag); r != nil {
			return r
		}
	}
	return nil
}

func write(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		if s := strings.Join(strings.Fields(n.Data), " "); s != "" {
			b.WriteString(s)
		} else if n.Data != "" && !strings.ContainsAny(n.Data, "\r\n") {
			b.WriteByte(' ')
		}
	case html.ElementNode:
		attrs := append([]html.Attribute(nil), n.Attr...)
		for i := range attrs {
			if attrs[i].Key == "class" {
				f := strings.Fields(attrs[i].Val)
				sort.Strings(f)
				attrs[i].Val = strings.Join(f, " ")
			}
		}
		sort.Slice(attrs, func(i, j int) bool { return attrs[i].Key < attrs[j].Key })
		b.WriteByte('<')
		b.WriteString(n.Data)
		for _, a := range attrs {
			b.WriteString(" " + a.Key + `="` + a.Val + `"`)
		}
		b.WriteByte('>')
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			write(b, c)
		}
		b.WriteString("</" + n.Data + ">")
	}
}

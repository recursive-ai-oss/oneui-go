package ui

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// DumpJSON describes one element (the root when from is nil) as JSON for
// tools and tests: kind, id, classes, text, bounds (relative to the parent),
// screen (absolute) and style, with the child elements nested when children
// is set. style lists the properties whose computed value differs from the
// initial value, or every property when allStyles is set.
func (t *Tree) DumpJSON(from *Element, allStyles, children bool) string {
	t.ensure()
	if from == nil {
		from = t.root
	}
	var b bytes.Buffer
	dumpElement(&b, from, allStyles, children)
	return b.String()
}

func jstr(b *bytes.Buffer, s string) {
	j, _ := json.Marshal(s)
	b.Write(j)
}

func jnum(b *bytes.Buffer, v float64) { b.WriteString(strconv.FormatFloat(v, 'g', -1, 64)) }

func jrect(b *bytes.Buffer, r Rect) {
	b.WriteString(`{"x":`)
	jnum(b, r.X)
	b.WriteString(`,"y":`)
	jnum(b, r.Y)
	b.WriteString(`,"w":`)
	jnum(b, r.W)
	b.WriteString(`,"h":`)
	jnum(b, r.H)
	b.WriteByte('}')
}

func dumpElement(b *bytes.Buffer, e *Element, allStyles, children bool) {
	b.WriteString(`{"kind":`)
	jstr(b, e.kind)
	if e.id != "" {
		b.WriteString(`,"id":`)
		jstr(b, e.id)
	}
	if len(e.classes) > 0 {
		b.WriteString(`,"classes":[`)
		for i, c := range e.classes {
			if i > 0 {
				b.WriteByte(',')
			}
			jstr(b, c)
		}
		b.WriteByte(']')
	}
	if e.text != "" {
		b.WriteString(`,"text":`)
		jstr(b, e.text)
	}
	b.WriteString(`,"bounds":`)
	jrect(b, e.bounds)
	b.WriteString(`,"screen":`)
	jrect(b, e.abs)
	b.WriteString(`,"style":{`)
	first := true
	init := initialComputed()
	for i := range props {
		cur := props[i].format(e.computed.v[i])
		if !allStyles && cur == props[i].format(init.v[i]) {
			continue
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		jstr(b, props[i].name)
		b.WriteByte(':')
		jstr(b, cur)
	}
	b.WriteByte('}')
	if children {
		b.WriteString(`,"children":[`)
		for i, c := range e.children {
			if i > 0 {
				b.WriteByte(',')
			}
			dumpElement(b, c, allStyles, true)
		}
		b.WriteByte(']')
	}
	b.WriteByte('}')
}

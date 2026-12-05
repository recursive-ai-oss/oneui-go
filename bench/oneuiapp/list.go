// Package oneuiapp is the benchmark list as a oneui component.
package oneuiapp

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneuibench"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// List renders Rows as an unordered list.
type List struct {
	oneui.Base
	Rows []Row `oneui:"state"`
}

// SetLabel changes the text of the row at index i.
func (l *List) SetLabel(i int, s string) {
	l.Rows[i].Label = s
	l.NotifyRowsChanged()
}

// SetAll changes the text of every row to label(row id) and sets its Done flag.
func (l *List) SetAll(label func(id int) string, done bool) {
	for i := range l.Rows {
		l.Rows[i].Label = label(l.Rows[i].ID)
		l.Rows[i].Done = done
	}
	l.NotifyRowsChanged()
}

// Row is one line of the list. It is declared here because the generator
// reads the types a template uses from the component's own package.
type Row struct {
	ID    int
	Label string
	Done  bool
}

// FromBench converts the shared rows.
func FromBench(in []bench.Row) []Row {
	out := make([]Row, len(in))
	for i, r := range in {
		out[i] = Row(r)
	}
	return out
}

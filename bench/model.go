// Package bench holds the same list application written three ways (oneui,
// templ and go-app) and the benchmarks that compare them. See METHOD.md.
package bench

import "strconv"

// Row is one line of the list every implementation renders.
type Row struct {
	ID    int
	Label string
	Done  bool
}

// Rows returns n rows in their initial state.
func Rows(n int) []Row {
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{ID: i + 1, Label: Label(i+1, 0), Done: i%3 == 0}
	}
	return rows
}

// Label is the text of row id in generation gen. Updates alternate between
// two generations so that every timed iteration changes the text.
func Label(id, gen int) string {
	return "Row " + strconv.Itoa(id) + " v" + strconv.Itoa(gen&1)
}

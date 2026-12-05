// Package goapp is the benchmark list as a go-app component.
package goapp

import (
	"strconv"

	"github.com/maxence-charriere/go-app/v10/pkg/app"
	"recursiveai.org/go/oneuibench"
)

// List renders Rows as an unordered list.
type List struct {
	app.Compo
	Rows []bench.Row
}

// Render implements app.Composer.
func (l *List) Render() app.UI {
	return app.Ul().Class("list").Body(
		app.Range(l.Rows).Slice(func(i int) app.UI {
			r := l.Rows[i]
			li := app.Li().Class("row")
			if r.Done {
				li = li.Class("done")
			}
			id := strconv.Itoa(r.ID)
			return li.Body(
				app.Span().Class("id").Text(id),
				app.A().Href("#/"+id).Text(r.Label),
			)
		}),
	)
}

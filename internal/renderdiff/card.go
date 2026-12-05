package renderdiff

import "recursiveai.org/go/oneui"

// Card is a child with a default and a named slot and a fallback.
type Card struct {
	oneui.Base
	Title string `oneui:"param,required"`
	Level int    `oneui:"param"`
	Mark  string `oneui:"param"`
	Notes string `oneui:"state"`
}

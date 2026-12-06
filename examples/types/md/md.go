package md

type Span struct {
	Text string
	Bold bool
}

type Block struct {
	Kind  string
	Spans []Span
}

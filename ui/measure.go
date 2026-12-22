package ui

import (
	"math"
	"strings"
	"unicode/utf8"
)

// TextStyle is the font and spacing a measurer needs for a run of text.
// LineHeight 0 means "normal" (the measurer's own line height).
type TextStyle struct {
	Family        string
	Size          float64
	Weight        int
	Italic        bool
	LineHeight    float64
	LetterSpacing float64
	WhiteSpace    WhiteSpace
}

// TextSize is the measured extent of a text run.
type TextSize struct {
	Width, Height float64
	Lines         int
}

// TextLine is one laid-out line: the byte range of the text it holds, its
// width, its top (relative to the run) and its height.
type TextLine struct {
	Start, Length int
	Width, Y      float64
	Height        float64
}

// TextMeasurer sizes text for layout. A tree takes one so that layout is
// independent of any font engine: the engine host supplies real shaping, and
// [MonospaceMeasurer] is the deterministic stand-in used by tests. The st a
// method is given is valid only during the call: copy what has to be kept.
type TextMeasurer interface {
	// Measure returns the size of text wrapped to maxWidth (+Inf for no wrap).
	Measure(text string, st *TextStyle, maxWidth float64) TextSize
	// Layout appends the lines of the wrapped text to lines and returns it.
	Layout(text string, st *TextStyle, maxWidth float64, lines []TextLine) []TextLine
}

// MonospaceMeasurer is a [TextMeasurer] with fixed-width glyphs: every
// character is 0.6 em wide plus the letter spacing, and a line is the style's
// line height or 1.2 em. It breaks only at spaces (and at newlines under
// WhiteSpacePre), counts no trailing space in a line's width and never splits
// a word.
type MonospaceMeasurer struct{}

func (MonospaceMeasurer) advance(st *TextStyle, n int) float64 {
	return float64(n) * (0.6*st.Size + st.LetterSpacing)
}

func (MonospaceMeasurer) lineHeight(st *TextStyle) float64 {
	if st.LineHeight > 0 {
		return st.LineHeight
	}
	return 1.2 * st.Size
}

// Measure implements [TextMeasurer].
func (m MonospaceMeasurer) Measure(text string, st *TextStyle, maxWidth float64) TextSize {
	var buf [4]TextLine
	lines := m.Layout(text, st, maxWidth, buf[:0])
	var w float64
	for _, l := range lines {
		w = math.Max(w, l.Width)
	}
	h := 0.0
	if n := len(lines); n > 0 {
		h = lines[n-1].Y + lines[n-1].Height
	}
	return TextSize{Width: w, Height: h, Lines: len(lines)}
}

// Layout implements [TextMeasurer].
func (m MonospaceMeasurer) Layout(text string, st *TextStyle, maxWidth float64, lines []TextLine) []TextLine {
	lh := m.lineHeight(st)
	add := func(start, end int) {
		lines = append(lines, TextLine{Start: start, Length: end - start, Width: m.advance(st, utf8.RuneCountInString(text[start:end])), Y: float64(len(lines)) * lh, Height: lh})
	}
	wrap := st.WhiteSpace == WhiteSpaceNormal && !math.IsInf(maxWidth, 1)
	var first [4]int
	paras := append(first[:0], 0)
	if st.WhiteSpace == WhiteSpacePre {
		for i := 0; i < len(text); i++ {
			if text[i] == '\n' {
				paras = append(paras, i+1)
			}
		}
	}
	for pi, ps := range paras {
		pe := len(text)
		if pi+1 < len(paras) {
			pe = paras[pi+1] - 1
		}
		para := text[ps:pe]
		if !wrap {
			add(ps, pe)
			continue
		}
		// greedy fill by words; the break space stays at the end of its line
		start := ps
		lineEnd := ps // end of the last word on the current line
		pos := 0
		for pos <= len(para) {
			next := strings.IndexByte(para[pos:], ' ')
			wordEnd := len(para)
			if next >= 0 {
				wordEnd = pos + next
			}
			cand := ps + wordEnd
			if lineEnd > start && m.advance(st, utf8.RuneCountInString(text[start:cand])) > maxWidth+1e-9 {
				add(start, lineEnd)
				start = lineEnd + 1
				for start < ps+len(para) && text[start-1] == ' ' && text[start] == ' ' {
					start++
				}
			}
			lineEnd = cand
			pos = wordEnd + 1
		}
		add(start, lineEnd)
	}
	return lines
}

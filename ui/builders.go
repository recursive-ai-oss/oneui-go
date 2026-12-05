package ui

// Box returns an empty container element (kind "Box").
func Box() *Element { return NewElement("Box") }

// Row returns a Box laid out left to right.
func Row() *Element { return Box().Row() }

// Column returns a Box laid out top to bottom.
func Column() *Element { return Box().Column() }

// Label returns a text element (kind "Label"); only labels draw text.
func Label(text string) *Element {
	e := NewElement("Label")
	e.text = text
	return e
}

// Button returns a focusable element with role "button" holding a label;
// onClick (which may be nil) runs when it is clicked or activated by key.
func Button(text string, onClick func()) *Element {
	b := NewElement("Button")
	b.role = "button"
	b.focusable = true
	_ = b.Add(Label(text))
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

// Image returns an element showing a registered image asset at a natural size of w by h.
func Image(asset string, w, h float64) *Element {
	e := NewElement("Image")
	e.asset, e.imgW, e.imgH = asset, w, h
	return e
}

// PixelImage is like [Image] but drawn with nearest-neighbour sampling.
func PixelImage(asset string, w, h float64) *Element {
	e := NewElement("PixelImage")
	e.asset, e.imgW, e.imgH, e.pixelated = asset, w, h, true
	return e
}

// Spacer returns an empty element that takes all free space (flex-grow 1).
func Spacer() *Element { return NewElement("Spacer").Grow(1) }

// Each returns a Box whose children follow the list items returns, one
// element per distinct item; see [BindChildren].
func Each[T comparable](items func() []T, build func(T) *Element) *Element {
	return BindChildren(Box(), items, build)
}

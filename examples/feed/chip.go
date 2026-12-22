package feed

import "recursiveai.org/go/oneui"

// Chip is a row's button. Its callbacks take a string and a named string, a
// bool, and a pointer.
type Chip struct {
	oneui.Base
	Label  string             `oneui:"param"`
	Look   Tone               `oneui:"param"`
	Fixed  Tone               `oneui:"param"`
	Item   *Message           `oneui:"param"`
	OnPick func(string, Tone) `oneui:"param"`
	OnPin  func(bool)         `oneui:"param"`
	OnOpen func(*Message)     `oneui:"param"`
}

// Press calls the three callbacks.
func (c *Chip) Press() {
	c.OnPick(c.Label, c.Fixed)
	c.OnPin(true)
	c.OnOpen(c.Item)
}

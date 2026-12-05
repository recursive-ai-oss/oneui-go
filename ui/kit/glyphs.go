package kit

import (
	"strings"

	"recursiveai.org/go/oneui/ui"
)

// InputDevice is the kind of device the user last used.
type InputDevice uint8

// Input devices.
const (
	Keyboard InputDevice = iota
	Mouse
	Gamepad
)

var deviceNames = []string{"Keyboard", "Mouse", "Gamepad"}

// String returns "Keyboard", "Mouse" or "Gamepad".
func (d InputDevice) String() string {
	if int(d) < len(deviceNames) {
		return deviceNames[d]
	}
	return "InputDevice(?)"
}

// ParseInputDevice parses a device name, ignoring case.
func ParseInputDevice(s string) (InputDevice, error) {
	for i, n := range deviceNames {
		if strings.EqualFold(n, s) {
			return InputDevice(i), nil
		}
	}
	return 0, ui.ErrInvalidArgument
}

// InputGlyphs maps actions to the names of their keys, buttons and mouse
// controls and follows the device the user last used, so a hint reads
// "Enter" on a keyboard and "A" on a gamepad.
type InputGlyphs struct {
	device  InputDevice
	version int
	names   map[string][3]string // action -> keyboard, mouse, gamepad
}

func newGlyphs() *InputGlyphs { return &InputGlyphs{names: map[string][3]string{}} }

// Device returns the device the user last used (Keyboard at the start).
func (g *InputGlyphs) Device() InputDevice { return g.device }

// Version counts device changes and bindings, for bindings that cache.
func (g *InputGlyphs) Version() int { return g.version }

// Bind names the control of an action on each device; an empty name means
// the device has none. A later binding of the same action replaces the
// earlier one. It returns g for chaining.
func (g *InputGlyphs) Bind(action, keyboard, mouse, gamepad string) *InputGlyphs {
	g.names[action] = [3]string{keyboard, mouse, gamepad}
	g.version++
	return g
}

// SetGamepad renames only the gamepad control of an action.
func (g *InputGlyphs) SetGamepad(action, name string) *InputGlyphs {
	n := g.names[action]
	n[Gamepad] = name
	g.names[action] = n
	g.version++
	return g
}

// SetDevice makes d the current device.
func (g *InputGlyphs) SetDevice(d InputDevice) {
	if g.device != d {
		g.device = d
		g.version++
	}
}

// NameFor returns the control name of the action on the current device, or
// on the nearest device that has one; device says which. The name is empty
// for an unknown action.
func (g *InputGlyphs) NameFor(action string) (name string, device InputDevice) {
	n, ok := g.names[action]
	if !ok {
		return "", g.device
	}
	order := map[InputDevice][3]InputDevice{
		Keyboard: {Keyboard, Mouse, Gamepad}, Mouse: {Mouse, Keyboard, Gamepad}, Gamepad: {Gamepad, Keyboard, Mouse},
	}[g.device]
	for _, d := range order {
		if n[d] != "" {
			return n[d], d
		}
	}
	return "", g.device
}

// Observe updates the current device from an input event.
func (g *InputGlyphs) Observe(e *ui.Event) {
	switch e.Kind {
	case ui.PointerMove, ui.PointerDown, ui.PointerUp, ui.PointerLeave, ui.Wheel:
		g.SetDevice(Mouse)
	case ui.KeyDown, ui.KeyUp, ui.TextInput, ui.Composition:
		g.SetDevice(Keyboard)
	case ui.Navigate, ui.Activate, ui.Cancel:
		g.SetDevice(Gamepad)
	}
}

// InputGlyph returns an image element showing the control of an action. It
// follows the current device on every Update: role "img", value
// "<device>:<name>" in lower case, and a class of the device name (or
// "unbound" when the action has no control).
//
// Options read: [ID].
func InputGlyph(g *InputGlyphs, action string, opt ...Option) *ui.Element {
	id := newOptions(opt).id
	e := ui.NewElement("InputGlyph").SetRole("img")
	if id != "" {
		e.Named(id)
	}
	e.OnUpdate(func(el *ui.Element) {
		name, dev := g.NameFor(action)
		for _, d := range deviceNames {
			el.SetClass(strings.ToLower(d), false)
		}
		el.SetClass("unbound", name == "")
		if name == "" {
			el.SetValue("")
			return
		}
		el.SetClass(strings.ToLower(dev.String()), true)
		el.SetValue(strings.ToLower(dev.String()) + ":" + name)
	})
	return e
}

// Art is a built-in image the kit draws: an SVG source and, for nine-slice
// images, the slice size.
type Art struct {
	ID    string
	Slice float64
	SVG   string
}

// Built-in art identifiers.
const (
	ArtCheck          = "kit/check"
	ArtChevronDown    = "kit/chevron-down"
	ArtFrame          = "kit/frame"
	ArtKeyCap         = "kit/keycap"
	ArtSortAscending  = "kit/sort-asc"
	ArtSortDescending = "kit/sort-desc"
	// FrameSlice and KeySlice are the nine-slice insets of the frame and key cap art.
	FrameSlice = 12.0
	KeySlice   = 8.0
)

// Assets lists the built-in art.
func Assets() []Art {
	svg := func(body string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`
	}
	return []Art{
		{ArtCheck, 0, svg(`<path d="M20 6 9 17l-5-5"/>`)},
		{ArtChevronDown, 0, svg(`<path d="m6 9 6 6 6-6"/>`)},
		{ArtFrame, FrameSlice, svg(`<rect x="1" y="1" width="22" height="22" rx="4"/>`)},
		{ArtKeyCap, KeySlice, svg(`<rect x="2" y="3" width="20" height="18" rx="3"/>`)},
		{ArtSortAscending, 0, svg(`<path d="m18 15-6-6-6 6"/>`)},
		{ArtSortDescending, 0, svg(`<path d="m6 9 6 6 6-6"/>`)},
	}
}

// GlyphArt returns the art id for a control name on a device: a gamepad
// button, a mouse button, or a key cap for the keyboard.
func GlyphArt(d InputDevice, name string) string {
	switch d {
	case Gamepad:
		return "kit/glyph/pad/" + name
	case Mouse:
		return "kit/glyph/mouse/" + name
	}
	return ArtKeyCap
}

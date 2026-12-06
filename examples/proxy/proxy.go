// Package proxy describes a custom element, <x-player>, with a typed proxy, and a component that
// uses it: its properties, events, slots and reference are checked when `oneui generate` runs.
package proxy

import "recursiveai.org/go/oneui"

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Mode is the theme of a player. Its constants are the values a template may write.
type Mode string

// The themes of a player.
const (
	Light Mode = "Light"
	Dark  Mode = "Dark"
)

// PlayerProxy is the typed view of <x-player>. A field is a property of the element, set from
// the template with a SetProperty change that carries the value's type; a oneui.Signal is an
// event, which `on:` subscribes to.
//
//oneui:element x-player
//oneui:slot header
type PlayerProxy struct {
	Src       string
	Volume    *int // nullable: the host may be sent null
	Muted     bool
	Mode      Mode
	ActiveTab string  `oneui:"name=activeTab"` // sent under its script name
	Duration  float64 `oneui:"readonly"`       // set by the element, never from a template

	TimeChanged oneui.Signal[string]   // an event with an argument
	Ended       oneui.Signal[struct{}] // an event with none
}

// Page uses a player.
type Page struct {
	oneui.Base
	Source string `oneui:"state"`
	Volume int    `oneui:"state"`
	Muted  bool   `oneui:"state"`
	Theme  Mode   `oneui:"state"`
	Time   string `oneui:"state"`
	Plays  int    `oneui:"state"`
	Player oneui.ProxyRef[PlayerProxy]
}

// OnTime handles the player's TimeChanged event.
func (p *Page) OnTime(t string) { p.SetTime(t) }

// OnEnded counts how often the player finished.
func (p *Page) OnEnded() { p.SetPlays(p.Plays + 1) }

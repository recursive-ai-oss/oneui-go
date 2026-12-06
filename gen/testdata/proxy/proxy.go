package proxy

import "recursiveai.org/go/oneui"

// Mode is the theme of the player.
type Mode string

// The modes of the player.
const (
	Light Mode = "Light"
	Dark  Mode = "Dark"
)

// PlayerProxy is the typed view of <x-player>.
//
//oneui:element x-player
//oneui:slot header
type PlayerProxy struct {
	Src         string
	Volume      *int
	Muted       bool
	Ratio       float64
	MaxItems    int
	ActiveTab   string `oneui:"name=activeTab"`
	Mode        Mode
	Items       []int
	Duration    float64 `oneui:"readonly"`
	TimeChanged oneui.Signal[string]
	Ended       oneui.Signal[struct{}]
	Moved       oneui.Signal[int]
	Probe       func() int
	Renamed     oneui.Signal[string] `oneui:"name=name-changed"`
}

// Page uses the player.
type Page struct {
	oneui.Base
	Count  int     `oneui:"state"`
	Name   string  `oneui:"state"`
	Agree  bool    `oneui:"state"`
	Ratio  float64 `oneui:"state"`
	Theme  Mode    `oneui:"state"`
	Player oneui.ProxyRef[PlayerProxy]
}

// OnStr takes the text of an event.
func (p *Page) OnStr(s string) { p.SetName(s) }

// Inc counts.
func (p *Page) Inc() { p.SetCount(p.Count + 1) }

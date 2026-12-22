package browser

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"recursiveai.org/go/oneui/changeset"
)

//go:embed oneui-browser.js
var glue string

// Glue returns the source of oneui-browser.js, the script the host drives. It
// defines globalThis.oneuiBrowser and nothing else, and may be served as a
// static file or evaluated by the page.
func Glue() string { return glue }

// MaxEventBytes is the largest event message [DecodeEvent] accepts: 4 MiB,
// enough for the value of a large text area.
const MaxEventBytes = 4 << 20

// ErrBadEvent is wrapped by every error [DecodeEvent] returns.
var ErrBadEvent = errors.New("browser: malformed event message")

// eventMessage is the JSON the script sends for one DOM event.
type eventMessage struct {
	Type    string  `json:"type"`
	ID      *uint32 `json:"id"`
	Target  uint32  `json:"target"`
	Related uint32  `json:"related"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Button  int     `json:"button"`
	Buttons int     `json:"buttons"`
	DX      float64 `json:"dx"`
	DY      float64 `json:"dy"`
	Key     string  `json:"key"`
	Code    string  `json:"code"`
	Repeat  bool    `json:"repeat"`
	Mods    uint8   `json:"mods"`
	Value   string  `json:"value"`
	Checked bool    `json:"checked"`
	Width   float64 `json:"iw"`
	Height  float64 `json:"ih"`
	Hidden  bool    `json:"hidden"`
}

// DecodeEvent decodes the message the script sends for a DOM event: the node
// whose listener fired and the event. The message is untrusted input from the
// page, so its size, ids and modifier bits are checked; a bad message is an
// error wrapping [ErrBadEvent], never a panic.
func DecodeEvent(data []byte) (node changeset.NodeID, ev changeset.Event, err error) {
	if len(data) > MaxEventBytes {
		return 0, ev, fmt.Errorf("%w: %d bytes, the limit is %d", ErrBadEvent, len(data), MaxEventBytes)
	}
	var m eventMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return 0, ev, fmt.Errorf("%w: %v", ErrBadEvent, err)
	}
	if m.Type == "" || len(m.Type) > 64 {
		return 0, ev, fmt.Errorf("%w: event type", ErrBadEvent)
	}
	if m.ID == nil || *m.ID < uint32(changeset.Root) {
		return 0, ev, fmt.Errorf("%w: node id", ErrBadEvent)
	}
	if m.Mods > 15 {
		return 0, ev, fmt.Errorf("%w: modifiers %d", ErrBadEvent, m.Mods)
	}
	for _, f := range []float64{m.X, m.Y, m.DX, m.DY, m.Width, m.Height} {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, ev, fmt.Errorf("%w: coordinate", ErrBadEvent)
		}
	}
	ev = changeset.Event{
		Type:          m.Type,
		InnerWidth:    m.Width,
		InnerHeight:   m.Height,
		Hidden:        m.Hidden,
		Target:        changeset.NodeID(m.Target),
		RelatedTarget: changeset.NodeID(m.Related),
		ClientX:       m.X,
		ClientY:       m.Y,
		Button:        m.Button,
		Buttons:       m.Buttons,
		DeltaX:        m.DX,
		DeltaY:        m.DY,
		Key:           m.Key,
		Code:          m.Code,
		Repeat:        m.Repeat,
		Modifiers:     changeset.Modifiers(m.Mods),
		Value:         m.Value,
		Checked:       m.Checked,
	}
	return changeset.NodeID(*m.ID), ev, nil
}

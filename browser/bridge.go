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

// scriptVersion is the version of the script this package needs; it equals
// SCRIPT_VERSION in oneui-browser.js.
const scriptVersion = 6

// MaxEventBytes is the largest event message [DecodeEvent] accepts: 4 MiB,
// enough for the value of a large text area.
const MaxEventBytes = 4 << 20

// ErrBadEvent is wrapped by every error [DecodeEvent] returns.
var ErrBadEvent = errors.New("browser: malformed event message")

// eventMessage is the JSON the script sends for one DOM event.
type eventMessage struct {
	Type       string  `json:"type"`
	ID         *uint32 `json:"id"`
	Target     uint32  `json:"target"`
	Related    uint32  `json:"related"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	PageX      float64 `json:"px"`
	PageY      float64 `json:"py"`
	OffsetX    float64 `json:"ox"`
	OffsetY    float64 `json:"oy"`
	ScreenX    float64 `json:"sx"`
	ScreenY    float64 `json:"sy"`
	Detail     int     `json:"detail"`
	Button     int     `json:"button"`
	Buttons    int     `json:"buttons"`
	PointerID  int     `json:"pointerId"`
	Pointer    string  `json:"pointerType"`
	Primary    bool    `json:"primary"`
	ContactW   float64 `json:"width"`
	ContactH   float64 `json:"height"`
	Pressure   float64 `json:"pressure"`
	Tangential float64 `json:"tangential"`
	TiltX      float64 `json:"tiltX"`
	TiltY      float64 `json:"tiltY"`
	Twist      float64 `json:"twist"`
	Altitude   float64 `json:"altitude"`
	Azimuth    float64 `json:"azimuth"`
	DX         float64 `json:"dx"`
	DY         float64 `json:"dy"`
	DZ         float64 `json:"dz"`
	DeltaMode  uint8   `json:"deltaMode"`
	Key        string  `json:"key"`
	Code       string  `json:"code"`
	Repeat     bool    `json:"repeat"`
	Location   uint8   `json:"location"`
	Composing  bool    `json:"composing"`
	InputType  string  `json:"inputType"`
	Data       string  `json:"data"`
	Mods       uint8   `json:"mods"`
	Value      string  `json:"value"`
	Checked    bool    `json:"checked"`
	Width      float64 `json:"iw"`
	Height     float64 `json:"ih"`
	Hidden     bool    `json:"hidden"`

	Touches        []touchMessage   `json:"touches"`
	TargetTouches  []touchMessage   `json:"targetTouches"`
	ChangedTouches []touchMessage   `json:"changedTouches"`
	Transfer       *transferMessage `json:"transfer"`
}

// touchMessage is one Touch as the array the script writes.
type touchMessage [12]float64

type transferMessage struct {
	Types   []string `json:"types"`
	Allowed string   `json:"allowed"`
	Effect  string   `json:"effect"`
}

// maxItems bounds the touch points and data types of one event.
const maxItems = 64

// effects are the names of effectAllowed and dropEffect (HTML, the drag data
// store). "uninitialized" allows everything.
var effects = map[string]changeset.DragEffects{
	"none": changeset.DragNone, "copy": changeset.DragCopy, "move": changeset.DragMove, "link": changeset.DragLink,
	"copyMove": changeset.DragCopy | changeset.DragMove, "copyLink": changeset.DragCopy | changeset.DragLink,
	"linkMove": changeset.DragLink | changeset.DragMove, "all": changeset.DragAll, "uninitialized": changeset.DragAll,
}

func effectName(e changeset.DragEffects) string {
	for _, n := range []string{"none", "copy", "move", "link", "copyMove", "copyLink", "linkMove", "all"} {
		if effects[n] == e {
			return n
		}
	}
	return ""
}

func touchPoints(m []touchMessage) ([]changeset.TouchPoint, error) {
	if len(m) > maxItems {
		return nil, fmt.Errorf("%w: %d touch points", ErrBadEvent, len(m))
	}
	var out []changeset.TouchPoint
	for _, t := range m {
		if !(t[1] >= 0 && t[1] <= math.MaxUint32) {
			return nil, fmt.Errorf("%w: touch target", ErrBadEvent)
		}
		out = append(out, changeset.TouchPoint{Identifier: int(t[0]), Target: changeset.NodeID(t[1]),
			ClientX: t[2], ClientY: t[3], PageX: t[4], PageY: t[5], ScreenX: t[6], ScreenY: t[7],
			RadiusX: t[8], RadiusY: t[9], RotationAngle: t[10], Force: t[11]})
	}
	return out, nil
}

// DecodeEvent decodes the message the script sends for a DOM event: the node
// whose listener fired and the event. The data of a drag, clipboard or input
// event is not in the message; its [changeset.DataTransfer] holds the types,
// with empty values the [Host] fills from the page. The message is untrusted
// input from the page, so its size, ids, counts and bits are checked; a bad
// message is an error wrapping [ErrBadEvent], never a panic.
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
	if m.DeltaMode > 2 || m.Location > 3 {
		return 0, ev, fmt.Errorf("%w: delta mode or key location", ErrBadEvent)
	}
	// JSON has no NaN or infinities, and a number too large for a float64
	// does not decode, so every coordinate here is finite.
	ev = changeset.Event{
		Type: m.Type, Target: changeset.NodeID(m.Target), RelatedTarget: changeset.NodeID(m.Related),
		ClientX: m.X, ClientY: m.Y, PageX: m.PageX, PageY: m.PageY, OffsetX: m.OffsetX, OffsetY: m.OffsetY,
		ScreenX: m.ScreenX, ScreenY: m.ScreenY, Detail: m.Detail, Button: m.Button, Buttons: m.Buttons,
		PointerID: m.PointerID, PointerType: m.Pointer, IsPrimary: m.Primary, Width: m.ContactW, Height: m.ContactH,
		Pressure: m.Pressure, TangentialPressure: m.Tangential, TiltX: m.TiltX, TiltY: m.TiltY, Twist: m.Twist,
		AltitudeAngle: m.Altitude, AzimuthAngle: m.Azimuth,
		DeltaX: m.DX, DeltaY: m.DY, DeltaZ: m.DZ, DeltaMode: changeset.DeltaMode(m.DeltaMode),
		Key: m.Key, Code: m.Code, Repeat: m.Repeat, Location: changeset.KeyLocation(m.Location),
		IsComposing: m.Composing, InputType: m.InputType, Data: m.Data, Modifiers: changeset.Modifiers(m.Mods),
		Value: m.Value, Checked: m.Checked, InnerWidth: m.Width, InnerHeight: m.Height, Hidden: m.Hidden,
	}
	if len(m.Touches)+len(m.TargetTouches)+len(m.ChangedTouches) > 0 {
		l := &changeset.TouchLists{}
		for _, x := range []struct {
			in  []touchMessage
			out *[]changeset.TouchPoint
		}{{m.Touches, &l.Touches}, {m.TargetTouches, &l.TargetTouches}, {m.ChangedTouches, &l.ChangedTouches}} {
			if *x.out, err = touchPoints(x.in); err != nil {
				return 0, changeset.Event{}, err
			}
		}
		ev.TouchLists = l
	}
	if t := m.Transfer; t != nil {
		if len(t.Types) > maxItems {
			return 0, changeset.Event{}, fmt.Errorf("%w: %d data types", ErrBadEvent, len(t.Types))
		}
		dt := changeset.NewDataTransfer()
		if e, ok := effects[t.Allowed]; ok {
			dt.EffectAllowed = e
		}
		dt.DropEffect = effects[t.Effect]
		for _, typ := range t.Types {
			if typ != "Files" {
				dt.SetData(typ, "")
			}
		}
		ev.DataTransfer = dt
	}
	return changeset.NodeID(*m.ID), ev, nil
}

// maxMediaStateBytes is the largest media state the script's answer may be.
const maxMediaStateBytes = 64 << 10

// decodeMediaState reads the script's answer about a media element. An unknown
// duration or position arrives as null and reads as NaN.
func decodeMediaState(data []byte) (s changeset.MediaState, ok bool) {
	if len(data) == 0 || len(data) > maxMediaStateBytes {
		return s, false
	}
	var m struct {
		Time, Duration, Volume, Rate, DefaultRate *float64
		Paused, Ended, Muted, Loop, Pitch         bool
		Pip, NoPip, Fullscreen                    bool
		Network                                   int
		Src                                       string
		Buffered, Seekable, Played                [][2]*float64
	}
	if json.Unmarshal(data, &m) != nil || len(m.Buffered) > maxItems || len(m.Seekable) > maxItems || len(m.Played) > maxItems {
		return s, false
	}
	num := func(f *float64) float64 {
		if f == nil {
			return math.NaN()
		}
		return *f
	}
	ranges := func(in [][2]*float64) (out []changeset.TimeRange) {
		for _, r := range in {
			out = append(out, changeset.TimeRange{Start: num(r[0]), End: num(r[1])})
		}
		return out
	}
	return changeset.MediaState{
		CurrentTime: num(m.Time), Duration: num(m.Duration), Volume: num(m.Volume), PlaybackRate: num(m.Rate),
		DefaultPlaybackRate: num(m.DefaultRate), Paused: m.Paused, Ended: m.Ended, Muted: m.Muted, Loop: m.Loop,
		PreservesPitch: m.Pitch, PictureInPicture: m.Pip, DisablePictureInPicture: m.NoPip, Fullscreen: m.Fullscreen,
		NetworkState: m.Network, CurrentSrc: m.Src, Buffered: ranges(m.Buffered), Seekable: ranges(m.Seekable),
		Played: ranges(m.Played),
	}, true
}

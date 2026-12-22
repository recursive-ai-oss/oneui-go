package changeset

import (
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// DeltaMode is the unit of a wheel event's deltas (UI Events,
// WheelEvent.deltaMode).
type DeltaMode uint8

// The units.
const (
	DeltaPixel DeltaMode = iota
	DeltaLine
	DeltaPage
)

// String returns "Pixel", "Line" or "Page".
func (m DeltaMode) String() string {
	return enumName([]string{"Pixel", "Line", "Page"}, "DeltaMode", uint8(m))
}

// KeyLocation says which of two or more keys of one name was pressed (UI
// Events, KeyboardEvent.location).
type KeyLocation uint8

// The locations.
const (
	LocationStandard KeyLocation = iota
	LocationLeft
	LocationRight
	LocationNumpad
)

// String returns "Standard", "Left", "Right" or "Numpad".
func (l KeyLocation) String() string {
	return enumName([]string{"Standard", "Left", "Right", "Numpad"}, "KeyLocation", uint8(l))
}

func enumName(names []string, typ string, v uint8) string {
	if int(v) < len(names) {
		return names[v]
	}
	return typ + "(" + strconv.Itoa(int(v)) + ")"
}

// DragEffects is a set of drag-and-drop operations (HTML, the drag data
// store's allowed effects and drop effect).
type DragEffects uint8

// The operations.
const (
	DragNone DragEffects = 0
	DragCopy DragEffects = 1
	DragMove DragEffects = 2
	DragLink DragEffects = 4
	DragAll  DragEffects = DragCopy | DragMove | DragLink
)

// DataTransfer is the data of a drag, of a clipboard event and of a paste or
// drop into a form control (HTML, DataTransfer). One value serves a whole drag:
// a dragstart handler fills it and drop reads it. Its methods accept a nil
// DataTransfer, which is empty and ignores writes. It belongs to the context's
// goroutine.
type DataTransfer struct {
	// Files are the dragged or pasted files.
	Files []*DataTransferFile
	// EffectAllowed is what the source of a drag allows; a dragstart
	// handler sets it.
	EffectAllowed DragEffects
	// DropEffect is the operation a dragenter or dragover handler that
	// accepts the drop chooses.
	DropEffect DragEffects

	formats []string
	data    map[string]string
}

// NewDataTransfer returns an empty store that allows every operation.
func NewDataTransfer() *DataTransfer { return &DataTransfer{EffectAllowed: DragAll} }

// format is the normalized form of a type name: lower case, with the legacy
// names "text" and "url" replaced (HTML, DataTransfer.getData).
func format(name string) string {
	switch name = strings.ToLower(name); name {
	case "text":
		return "text/plain"
	case "url":
		return "text/uri-list"
	}
	return name
}

// Types lists the types that have data, in the order they were first set,
// followed by "Files" when there are files.
func (d *DataTransfer) Types() []string {
	if d == nil {
		return nil
	}
	t := slices.Clone(d.formats)
	if len(d.Files) > 0 {
		t = append(t, "Files")
	}
	return t
}

// Data returns the data of a type such as "text/plain", or "".
func (d *DataTransfer) Data(typ string) string {
	if d == nil {
		return ""
	}
	return d.data[format(typ)]
}

// SetData sets the data of a type.
func (d *DataTransfer) SetData(typ, value string) {
	if d == nil {
		return
	}
	typ = format(typ)
	if d.data == nil {
		d.data = map[string]string{}
	}
	if _, ok := d.data[typ]; !ok {
		d.formats = append(d.formats, typ)
	}
	d.data[typ] = value
}

// ClearData removes the data of the given types, or of every type when none is
// given. Files stay.
func (d *DataTransfer) ClearData(types ...string) {
	if d == nil {
		return
	}
	if len(types) == 0 {
		d.formats, d.data = nil, nil
		return
	}
	for _, t := range types {
		t = format(t)
		if _, ok := d.data[t]; ok {
			delete(d.data, t)
			d.formats = slices.DeleteFunc(d.formats, func(f string) bool { return f == t })
		}
	}
}

// ErrNoContent is returned by [DataTransferFile.Open] for a file whose content
// the host does not supply.
var ErrNoContent = errors.New("changeset: the file has no content to read")

// DataTransferFile is one dragged or pasted file.
type DataTransferFile struct {
	Name     string
	MIMEType string
	Size     int64
	// Path is the file's path on this machine where the host has one, and
	// "" in a browser.
	Path string
	// Content opens the file's bytes; the host sets it.
	Content func() (io.ReadCloser, error)
}

// Open returns the file's content. In a browser the content arrives
// asynchronously: read it on a goroutine of its own, not in the handler.
func (f *DataTransferFile) Open() (io.ReadCloser, error) {
	if f == nil || f.Content == nil {
		return nil, ErrNoContent
	}
	return f.Content()
}

// TouchPoint is one finger or stylus on a touch surface (Touch Events, Touch).
type TouchPoint struct {
	Identifier       int
	Target           NodeID
	ClientX, ClientY float64
	PageX, PageY     float64
	ScreenX, ScreenY float64
	RadiusX, RadiusY float64
	RotationAngle    float64
	Force            float64
}

// TouchLists are the three lists of a touch event.
type TouchLists struct {
	Touches        []TouchPoint // every point on the surface
	TargetTouches  []TouchPoint // those that started on the event's target
	ChangedTouches []TouchPoint // those this event is about
}

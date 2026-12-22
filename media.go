package oneui

import (
	"fmt"
	"math"

	"recursiveai.org/go/oneui/changeset"
)

// ErrNoMedia is returned by a [MediaElement] method when the document holds no
// media elements or the element is not one. It wraps [ErrInvalidOperation].
var ErrNoMedia = fmt.Errorf("%w: no media element here", ErrInvalidOperation)

// WithMediaHost sets what drives audio and video elements. By default the sink
// does, when it implements [changeset.MediaHost].
func WithMediaHost(h changeset.MediaHost) Option { return func(c *Context) { c.media = h } }

// SetMediaHost replaces what drives audio and video elements; nil means none.
func (c *Context) SetMediaHost(h changeset.MediaHost) { c.media = h }

// MediaElement drives the audio or video element of an [ElementRef]. Every
// method commits pending changes first, so the element exists, and so none may
// be called while the component is building or updating.
type MediaElement struct{ ref *ElementRef }

// Media returns the media methods of the referenced element.
func (r *ElementRef) Media() MediaElement { return MediaElement{r} }

func (m MediaElement) host() (changeset.MediaHost, NodeID, error) {
	if err := m.ref.check(); err != nil {
		return nil, 0, err
	}
	c := m.ref.ctx
	if c.media == nil {
		return nil, 0, ErrNoMedia
	}
	if err := c.Commit(); err != nil {
		return nil, 0, err
	}
	return c.media, m.ref.node, nil
}

// State reads the element: its position, duration, volume, rates, flags and
// time ranges.
func (m MediaElement) State() (changeset.MediaState, error) {
	h, n, err := m.host()
	if err != nil {
		return changeset.MediaState{}, err
	}
	s, ok := h.MediaState(n)
	if !ok {
		return s, ErrNoMedia
	}
	return s, nil
}

func (m MediaElement) control(op changeset.MediaOp, v float64) (bool, error) {
	h, n, err := m.host()
	if err != nil {
		return false, err
	}
	if _, ok := h.MediaState(n); !ok {
		return false, ErrNoMedia
	}
	// The events the command raises and what their handlers change are one
	// batch.
	var took bool
	m.ref.ctx.Batch(func() { took = h.ControlMedia(n, changeset.MediaCommand{Op: op, Value: v}) })
	return took, nil
}

func (m MediaElement) do(op changeset.MediaOp, v float64) error {
	_, err := m.control(op, v)
	return err
}

func asNumber(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Play is element.play(). The play and playing events say when it started.
func (m MediaElement) Play() error { return m.do(changeset.MediaPlay, 0) }

// Pause is element.pause().
func (m MediaElement) Pause() error { return m.do(changeset.MediaPause, 0) }

// Load is element.load().
func (m MediaElement) Load() error { return m.do(changeset.MediaLoad, 0) }

// finite refuses a NaN or an infinity, which HTML's media members do not take.
func (m MediaElement) finite(op changeset.MediaOp, what string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: %s %v is not a finite number", ErrInvalidArgument, what, v)
	}
	return m.do(op, v)
}

// Seek sets currentTime, in seconds. A NaN or an infinity is
// [ErrInvalidArgument].
func (m MediaElement) Seek(seconds float64) error {
	return m.finite(changeset.MediaSeek, "time", seconds)
}

// FastSeek is element.fastSeek(seconds). A NaN or an infinity is
// [ErrInvalidArgument].
func (m MediaElement) FastSeek(seconds float64) error {
	return m.finite(changeset.MediaFastSeek, "time", seconds)
}

// SetVolume sets volume, 0 to 1.
func (m MediaElement) SetVolume(v float64) error {
	if !(v >= 0 && v <= 1) {
		return fmt.Errorf("%w: volume %v is not 0 to 1", ErrInvalidArgument, v)
	}
	return m.do(changeset.MediaSetVolume, v)
}

// SetMuted sets muted.
func (m MediaElement) SetMuted(on bool) error { return m.do(changeset.MediaSetMuted, asNumber(on)) }

// SetPlaybackRate sets playbackRate. A NaN or an infinity is
// [ErrInvalidArgument].
func (m MediaElement) SetPlaybackRate(rate float64) error {
	return m.finite(changeset.MediaSetPlaybackRate, "rate", rate)
}

// SetDefaultPlaybackRate sets defaultPlaybackRate. A NaN or an infinity is
// [ErrInvalidArgument].
func (m MediaElement) SetDefaultPlaybackRate(rate float64) error {
	return m.finite(changeset.MediaSetDefaultPlaybackRate, "rate", rate)
}

// SetPreservesPitch sets preservesPitch.
func (m MediaElement) SetPreservesPitch(on bool) error {
	return m.do(changeset.MediaSetPreservesPitch, asNumber(on))
}

// SetLoop sets loop.
func (m MediaElement) SetLoop(on bool) error { return m.do(changeset.MediaSetLoop, asNumber(on)) }

// SetDisablePictureInPicture sets disablePictureInPicture.
func (m MediaElement) SetDisablePictureInPicture(on bool) error {
	return m.do(changeset.MediaSetDisablePictureInPicture, asNumber(on))
}

// EnterFullscreen shows the element on the whole screen.
func (m MediaElement) EnterFullscreen() error { return m.do(changeset.MediaEnterFullscreen, 0) }

// ExitFullscreen leaves fullscreen.
func (m MediaElement) ExitFullscreen() error { return m.do(changeset.MediaExitFullscreen, 0) }

// RequestPictureInPicture shows a video in a small window above the others and
// reports whether the document took the request: not for an audio element, nor
// a video that disables it, nor where the system has no such window.
func (m MediaElement) RequestPictureInPicture() (bool, error) {
	return m.control(changeset.MediaRequestPictureInPicture, 0)
}

// ExitPictureInPicture closes that window and reports whether this element was
// in it.
func (m MediaElement) ExitPictureInPicture() (bool, error) {
	return m.control(changeset.MediaExitPictureInPicture, 0)
}

// CanPlayType is element.canPlayType(mimeType): "", "maybe" or "probably".
func (m MediaElement) CanPlayType(mimeType string) (string, error) {
	h, n, err := m.host()
	if err != nil {
		return "", err
	}
	return h.CanPlayType(n, mimeType), nil
}

package dom

import (
	"math"

	"recursiveai.org/go/oneui/changeset"
)

// The document models a media element as a clip of 60 seconds with no clock:
// the position moves only when it is set.
const mediaDuration = 60

func (d *Document) media(id changeset.NodeID) *Node {
	n := d.nodes.get(id)
	if n == nil || n.ns != "" || n.tag != "audio" && n.tag != "video" {
		return nil
	}
	if n.player == nil {
		_, loop := n.attrs.get("loop")
		_, muted := n.attrs.get("muted")
		_, noPiP := n.attrs.get("disablepictureinpicture")
		src, _ := n.attrs.get("src")
		n.player = &changeset.MediaState{Duration: mediaDuration, Volume: 1, PlaybackRate: 1, DefaultPlaybackRate: 1,
			Paused: true, PreservesPitch: true, Loop: loop, Muted: muted, DisablePictureInPicture: noPiP,
			CurrentSrc: src, NetworkState: 1}
		if src == "" {
			n.player.NetworkState = 0
		}
	}
	return n
}

// MediaState implements [changeset.MediaHost].
func (d *Document) MediaState(id changeset.NodeID) (changeset.MediaState, bool) {
	n := d.media(id)
	if n == nil {
		return changeset.MediaState{}, false
	}
	s := *n.player
	s.PictureInPicture = d.pip == n
	s.Fullscreen = d.fullscreen == n
	all := []changeset.TimeRange{{Start: 0, End: s.Duration}}
	s.Buffered, s.Seekable = all, []changeset.TimeRange{{Start: 0, End: s.Duration}}
	if s.CurrentTime > 0 {
		s.Played = []changeset.TimeRange{{Start: 0, End: s.CurrentTime}}
	}
	return s, true
}

// CanPlayType implements [changeset.MediaHost]; the document plays nothing.
func (d *Document) CanPlayType(changeset.NodeID, string) string { return "" }

// ControlMedia implements [changeset.MediaHost], raising the media events the
// command causes. Tests may call it to act as the user of the element's own
// controls.
func (d *Document) ControlMedia(id changeset.NodeID, cmd changeset.MediaCommand) bool {
	n := d.media(id)
	if n == nil {
		return false
	}
	p, v, on := n.player, cmd.Value, cmd.Value != 0
	raise := func(types ...string) {
		for _, t := range types {
			d.emit(n, changeset.Event{Type: t})
		}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	took := true
	switch cmd.Op {
	case changeset.MediaPlay:
		if p.Paused {
			if p.Ended {
				p.CurrentTime, p.Ended = 0, false
			}
			p.Paused = false
			raise("play", "playing")
		}
	case changeset.MediaPause:
		if !p.Paused {
			p.Paused = true
			raise("timeupdate", "pause")
		}
	case changeset.MediaLoad:
		p.CurrentTime, p.Paused, p.Ended, p.PlaybackRate = 0, true, false, p.DefaultPlaybackRate
		raise("emptied", "loadstart", "durationchange", "loadedmetadata", "loadeddata", "canplay", "canplaythrough")
	case changeset.MediaSeek, changeset.MediaFastSeek:
		p.CurrentTime = min(max(v, 0), p.Duration)
		p.Ended = p.CurrentTime == p.Duration && !p.Loop
		raise("seeking", "timeupdate", "seeked")
		if p.Ended {
			if !p.Paused {
				p.Paused = true
				raise("pause")
			}
			raise("ended")
		}
	case changeset.MediaSetVolume:
		if v = min(max(v, 0), 1); v != p.Volume {
			p.Volume = v
			raise("volumechange")
		}
	case changeset.MediaSetMuted:
		if on != p.Muted {
			p.Muted = on
			raise("volumechange")
		}
	case changeset.MediaSetPlaybackRate:
		if v != p.PlaybackRate {
			p.PlaybackRate = v
			raise("ratechange")
		}
	case changeset.MediaSetDefaultPlaybackRate:
		if v != p.DefaultPlaybackRate {
			p.DefaultPlaybackRate = v
			raise("ratechange")
		}
	case changeset.MediaSetPreservesPitch:
		p.PreservesPitch = on
	case changeset.MediaSetLoop:
		p.Loop = on
	case changeset.MediaSetDisablePictureInPicture:
		p.DisablePictureInPicture = on
		if on && d.pip == n {
			d.pip = nil
			raise("leavepictureinpicture")
		}
	case changeset.MediaEnterFullscreen:
		d.requestFullscreen(n)
	case changeset.MediaExitFullscreen:
		if d.fullscreen == n {
			d.exitFullscreen()
		}
	case changeset.MediaRequestPictureInPicture:
		took = n.tag == "video" && !p.DisablePictureInPicture && d.attached(n)
		if took && d.pip != n {
			if d.pip != nil {
				d.emit(d.pip, changeset.Event{Type: "leavepictureinpicture"})
			}
			d.pip = n
			raise("enterpictureinpicture")
		}
	case changeset.MediaExitPictureInPicture:
		if took = d.pip == n; took {
			d.pip = nil
			raise("leavepictureinpicture")
		}
	default:
		took = false
	}
	d.flushEvents()
	return took
}

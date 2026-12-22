package changeset

// MediaOp is what a [MediaCommand] asks of an audio or video element (HTML,
// media elements; Picture-in-Picture).
type MediaOp uint8

// The operations. Those that set something take it in [MediaCommand.Value],
// booleans as 1 or 0.
const (
	MediaPlay MediaOp = iota
	MediaPause
	MediaLoad
	MediaSeek     // currentTime = Value, in seconds
	MediaFastSeek // fastSeek(Value)
	MediaSetVolume
	MediaSetMuted
	MediaSetPlaybackRate
	MediaSetDefaultPlaybackRate
	MediaSetPreservesPitch
	MediaSetLoop
	MediaSetDisablePictureInPicture
	MediaEnterFullscreen
	MediaExitFullscreen
	MediaRequestPictureInPicture
	MediaExitPictureInPicture
)

// MediaCommand is one call on a media element.
type MediaCommand struct {
	Op    MediaOp
	Value float64
}

// TimeRange is one range of a media element's buffered, seekable or played
// ranges, in seconds.
type TimeRange struct{ Start, End float64 }

// MediaError is why a media element failed, the code of its error attribute
// (HTML, MediaError).
type MediaError uint8

// The codes.
const (
	MediaErrorNone MediaError = iota
	MediaErrorAborted
	MediaErrorNetwork
	MediaErrorDecode
	MediaErrorSrcNotSupported
)

// String returns the code's name, for example "Decode".
func (e MediaError) String() string {
	return enumName([]string{"None", "Aborted", "Network", "Decode", "SrcNotSupported"}, "MediaError", uint8(e))
}

// MediaState is what an audio or video element says of itself.
type MediaState struct {
	CurrentTime             float64
	Duration                float64 // NaN when unknown
	Volume                  float64 // 0 to 1
	PlaybackRate            float64
	DefaultPlaybackRate     float64
	Paused                  bool
	Ended                   bool
	Muted                   bool
	Loop                    bool
	PreservesPitch          bool
	PictureInPicture        bool // the video is in picture-in-picture
	DisablePictureInPicture bool
	Fullscreen              bool
	NetworkState            int // 0 empty, 1 idle, 2 loading, 3 no source
	Error                   MediaError
	CurrentSrc              string
	Buffered                []TimeRange
	Seekable                []TimeRange
	Played                  []TimeRange
}

// MediaHost is the optional interface of a sink that holds audio and video
// elements. Like queries, none of it travels in change sets.
type MediaHost interface {
	// MediaState reports the state of media element n; ok is false when n is
	// not one the host knows.
	MediaState(n NodeID) (s MediaState, ok bool)
	// ControlMedia carries out cmd on element n and reports whether it was
	// taken. A refused play, for instance by a page's autoplay policy, is
	// reported by the element's events.
	ControlMedia(n NodeID, cmd MediaCommand) bool
	// CanPlayType is HTMLMediaElement.canPlayType: "", "maybe" or
	// "probably".
	CanPlayType(n NodeID, mimeType string) string
}

package ui

import (
	"fmt"
	"math"
)

// Vec2 is a two-component vector, tweened by [TweenSet.Vec2].
type Vec2 struct{ X, Y float64 }

// Vec3 is a three-component vector.
type Vec3 struct{ X, Y, Z float64 }

// Vec4 is a four-component vector.
type Vec4 struct{ X, Y, Z, W float64 }

// TweenTarget receives the eased progress of a custom tween.
type TweenTarget interface {
	// Apply is called with the eased progress, normally 0..1 (curves such as
	// back and elastic overshoot).
	Apply(progress float64)
	// Label names the tween in [TweenSet.Snapshot].
	Label() string
}

// TweenInfo describes one running top-level tween.
type TweenInfo struct {
	// ID counts from 1 in creation order across the set, children included.
	ID int64
	// Kind is "value", "sequence", "parallel", "delay" or "call".
	Kind string
	// Name is the [Tween.SetName] text, empty when unnamed.
	Name string
	// Label is the custom target's label, empty otherwise.
	Label string
	// Elapsed and Duration are seconds; Duration includes the delay and all
	// repeats, and is +Inf for a tween that repeats forever.
	Elapsed, Duration float64
	// Progress is Elapsed/Duration, 0 when Duration is infinite.
	Progress float64
	// Paused reports a paused tween.
	Paused bool
	// Children counts the members of a group.
	Children int
}

type tweenNode struct {
	id       int64
	kind     string
	name     string
	label    string
	duration float64 // one play, leaves only
	delay    float64
	plays    int // 0 repeats forever
	yoyo     bool
	ease     Easing
	elapsed  float64
	paused   bool
	started  bool
	done     bool
	fired    bool
	inGroup  bool
	curPlay  int
	children []*tweenNode
	apply    func(p float64) // receives eased progress
	call     func()
	onDone   func()
}

func (n *tweenNode) isGroup() bool { return n.kind == "sequence" || n.kind == "parallel" }

// playLen is the length of one play.
func (n *tweenNode) playLen() float64 {
	switch n.kind {
	case "sequence":
		var s float64
		for _, c := range n.children {
			s += c.total()
		}
		return s
	case "parallel":
		var m float64
		for _, c := range n.children {
			m = math.Max(m, c.total())
		}
		return m
	}
	return n.duration
}

func (n *tweenNode) total() float64 {
	if n.plays == 0 {
		return math.Inf(1)
	}
	return n.delay + n.playLen()*float64(n.plays)
}

// setElapsed moves the node to time e, applying values on the way and firing
// the completion callback once when the end is reached.
func (n *tweenNode) setElapsed(e float64) {
	total := n.total()
	if e > total {
		e = total
	}
	if e < 0 {
		e = 0
	}
	if e > 0 {
		n.started = true
	}
	n.elapsed = e
	n.update(total)
	if e >= total && !n.fired {
		n.fired = true
		if n.onDone != nil {
			n.onDone()
		}
	}
}

func (n *tweenNode) update(total float64) {
	if n.elapsed < n.delay {
		return
	}
	local := n.elapsed - n.delay
	dur := n.playLen()
	var play int
	var frac float64
	switch {
	case dur == 0:
		play, frac = 0, 1
	case n.plays != 0 && n.elapsed >= total:
		play, frac = n.plays-1, 1
	default:
		pf := local / dur
		play = int(math.Floor(pf))
		frac = pf - float64(play)
	}
	if play != n.curPlay {
		n.curPlay = play
		for _, c := range n.children {
			c.resetPlay()
		}
	}
	rev := n.yoyo && play%2 == 1
	p := frac
	if rev {
		p = 1 - frac
	}
	switch n.kind {
	case "value":
		if n.apply != nil {
			n.apply(n.ease.Evaluate(p))
		}
	case "call":
		if !n.fired && n.call != nil {
			n.call()
		}
	case "sequence":
		lt := p * dur
		var off float64
		for _, c := range n.children {
			ct := c.total()
			switch {
			case lt >= off+ct:
				c.setElapsed(ct)
			case lt > off || (lt == off && lt > 0):
				c.setElapsed(lt - off)
			}
			off += ct
		}
	case "parallel":
		lt := p * dur
		for _, c := range n.children {
			c.setElapsed(math.Min(lt, c.total()))
		}
	}
}

func (n *tweenNode) resetPlay() {
	n.fired = false
	n.elapsed = 0
	n.curPlay = 0
	for _, c := range n.children {
		c.resetPlay()
	}
}

func (n *tweenNode) kill() {
	n.done = true
	for _, c := range n.children {
		c.kill()
	}
}

// TweenSet owns running tweens and advances them together. The zero value
// is ready to use. A TweenSet is not safe for concurrent use.
type TweenSet struct {
	nextID    int64
	time      float64
	scale     float64
	scaleSet  bool
	paused    bool
	active    []*tweenNode
	advancing bool
}

// NewTweenSet returns an empty set with time scale 1.
func NewTweenSet() *TweenSet { return &TweenSet{scale: 1, scaleSet: true} }

func (s *TweenSet) timeScale() float64 {
	if !s.scaleSet {
		return 1
	}
	return s.scale
}

// Time returns the set's own clock: the sum of the scaled seconds advanced
// while not paused.
func (s *TweenSet) Time() float64 { return s.time }

// ActiveCount returns the number of running top-level tweens.
func (s *TweenSet) ActiveCount() int { return len(s.active) }

// TimeScale returns the multiplier applied to every Advance; 1 by default.
func (s *TweenSet) TimeScale() float64 { return s.timeScale() }

// SetTimeScale sets the Advance multiplier. A negative or non-finite scale
// returns [ErrInvalidArgument].
func (s *TweenSet) SetTimeScale(scale float64) error {
	if scale < 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return argErr("time scale %g", scale)
	}
	s.scale, s.scaleSet = scale, true
	return nil
}

// Paused reports whether the whole set is paused.
func (s *TweenSet) Paused() bool { return s.paused }

// SetPaused pauses or resumes the whole set; while paused Advance does
// nothing, not even to the set's clock.
func (s *TweenSet) SetPaused(p bool) { s.paused = p }

// Advance moves every running, unpaused tween forward by seconds times the
// time scale, applying values and firing callbacks. A negative or non-finite
// duration returns [ErrInvalidArgument]. Tweens started by callbacks begin
// on the next call.
func (s *TweenSet) Advance(seconds float64) error {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return argErr("advance by %g seconds", seconds)
	}
	if s.paused {
		return nil
	}
	dt := seconds * s.timeScale()
	s.time += dt
	snapshot := append([]*tweenNode(nil), s.active...)
	for _, n := range snapshot {
		if n.done || n.paused {
			continue
		}
		n.setElapsed(n.elapsed + dt)
		if n.elapsed >= n.total() {
			n.kill()
		}
	}
	s.compact()
	return nil
}

func (s *TweenSet) compact() {
	out := s.active[:0]
	for _, n := range s.active {
		if !n.done {
			out = append(out, n)
		}
	}
	for i := len(out); i < len(s.active); i++ {
		s.active[i] = nil
	}
	s.active = out
}

// CancelAll stops every running tween without calling any callback. Values
// stay where they were.
func (s *TweenSet) CancelAll() {
	for _, n := range s.active {
		n.kill()
	}
	s.active = s.active[:0]
}

// Snapshot appends one [TweenInfo] per running top-level tween, in creation
// order, to dst and returns the extended slice.
func (s *TweenSet) Snapshot(dst []TweenInfo) []TweenInfo {
	for _, n := range s.active {
		total := n.total()
		p := 0.0
		if !math.IsInf(total, 1) && total > 0 {
			p = n.elapsed / total
		}
		dst = append(dst, TweenInfo{ID: n.id, Kind: n.kind, Name: n.name, Label: n.label,
			Elapsed: n.elapsed, Duration: total, Progress: p, Paused: n.paused, Children: len(n.children)})
	}
	return dst
}

func (s *TweenSet) add(kind string, dur float64, opts []TweenOption) (Tween, error) {
	if dur < 0 || math.IsNaN(dur) || math.IsInf(dur, 0) {
		return Tween{}, argErr("tween duration %g", dur)
	}
	s.nextID++
	n := &tweenNode{id: s.nextID, kind: kind, duration: dur, plays: 1}
	t := Tween{set: s, n: n, id: n.id}
	for _, o := range opts {
		if err := o(t); err != nil {
			return Tween{}, err
		}
	}
	s.active = append(s.active, n)
	return t, nil
}

// TweenOption configures a tween at creation; see [WithDelay], [WithEase],
// [WithRepeat], [WithRepeatForever], [WithName], [WithOnComplete] and
// [Paused].
type TweenOption func(Tween) error

// WithDelay waits seconds before the tween starts.
func WithDelay(seconds float64) TweenOption {
	return func(t Tween) error { return t.SetDelay(seconds) }
}

// WithEase shapes the progress of each play.
func WithEase(e Easing) TweenOption { return func(t Tween) error { t.SetEase(e); return nil } }

// WithEaseText is WithEase with CSS easing text; bad text fails creation.
func WithEaseText(text string) TweenOption {
	return func(t Tween) error { return t.SetEaseText(text) }
}

// WithRepeat plays the tween plays times, running back and forth when yoyo.
func WithRepeat(plays int, yoyo bool) TweenOption {
	return func(t Tween) error { return t.SetRepeat(plays, yoyo) }
}

// WithRepeatForever plays the tween until cancelled.
func WithRepeatForever(yoyo bool) TweenOption {
	return func(t Tween) error { return t.SetRepeatForever(yoyo) }
}

// WithName names the tween for [TweenSet.Snapshot].
func WithName(name string) TweenOption { return func(t Tween) error { t.SetName(name); return nil } }

// WithOnComplete calls fn once when the tween reaches its end; cancelling
// does not call it.
func WithOnComplete(fn func()) TweenOption {
	return func(t Tween) error { t.OnComplete(fn); return nil }
}

// Paused creates the tween paused; resume it with [Tween.Resume].
func Paused() TweenOption { return func(t Tween) error { return t.Pause() } }

// Number tweens a number from from to to over seconds, calling apply with
// each new value. A negative duration or a bad option returns an error.
func (s *TweenSet) Number(from, to, seconds float64, apply func(float64), opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = func(p float64) { apply(from + (to-from)*p) }
	}
	return t, err
}

// Color tweens a colour. Channels interpolate premultiplied by alpha, so
// fading from a transparent colour does not pass through its tint.
func (s *TweenSet) Color(from, to Color, seconds float64, apply func(Color), opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = func(p float64) { apply(lerpColor(from, to, p)) }
	}
	return t, err
}

func lerpColor(a, b Color, p float64) Color {
	pm := func(c Color) [4]float64 {
		al := float64(c.A) / 255
		return [4]float64{float64(c.R) * al, float64(c.G) * al, float64(c.B) * al, float64(c.A)}
	}
	x, y := pm(a), pm(b)
	var m [4]float64
	for i := range m {
		m[i] = x[i] + (y[i]-x[i])*p
	}
	if m[3] <= 0 {
		return Color{}
	}
	un := func(v float64) uint8 {
		v = v * 255 / m[3]
		return uint8(math.Max(0, math.Min(255, math.Floor(v+0.5))))
	}
	return Color{un(m[0]), un(m[1]), un(m[2]), uint8(math.Max(0, math.Min(255, math.Floor(m[3]+0.5))))}
}

// Vec2 tweens a [Vec2].
func (s *TweenSet) Vec2(from, to Vec2, seconds float64, apply func(Vec2), opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = func(p float64) {
			apply(Vec2{from.X + (to.X-from.X)*p, from.Y + (to.Y-from.Y)*p})
		}
	}
	return t, err
}

// Vec3 tweens a [Vec3].
func (s *TweenSet) Vec3(from, to Vec3, seconds float64, apply func(Vec3), opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = func(p float64) {
			apply(Vec3{from.X + (to.X-from.X)*p, from.Y + (to.Y-from.Y)*p, from.Z + (to.Z-from.Z)*p})
		}
	}
	return t, err
}

// Vec4 tweens a [Vec4].
func (s *TweenSet) Vec4(from, to Vec4, seconds float64, apply func(Vec4), opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = func(p float64) {
			apply(Vec4{from.X + (to.X-from.X)*p, from.Y + (to.Y-from.Y)*p, from.Z + (to.Z-from.Z)*p, from.W + (to.W-from.W)*p})
		}
	}
	return t, err
}

// Custom drives a [TweenTarget] with the eased progress.
func (s *TweenSet) Custom(target TweenTarget, seconds float64, opts ...TweenOption) (Tween, error) {
	t, err := s.add("value", seconds, opts)
	if err == nil {
		t.n.apply = target.Apply
		t.n.label = target.Label()
	}
	return t, err
}

// Delay is a tween that only waits; it is useful inside a [TweenSet.Sequence].
func (s *TweenSet) Delay(seconds float64, opts ...TweenOption) (Tween, error) {
	return s.add("delay", seconds, opts)
}

// Call runs fn on the next Advance, or at its place in a sequence.
func (s *TweenSet) Call(fn func(), opts ...TweenOption) (Tween, error) {
	t, err := s.add("call", 0, opts)
	if err == nil {
		t.n.call = fn
	}
	return t, err
}

// Sequence runs the children one after another. The children must be live,
// unstarted, top-level tweens of this set that repeat a finite number of
// times; afterwards only the group is controlled. Otherwise it returns
// [ErrTween].
func (s *TweenSet) Sequence(children []Tween, opts ...TweenOption) (Tween, error) {
	return s.group("sequence", children, opts)
}

// Parallel runs the children together; the group ends with the longest.
// The rules for children are those of [TweenSet.Sequence].
func (s *TweenSet) Parallel(children []Tween, opts ...TweenOption) (Tween, error) {
	return s.group("parallel", children, opts)
}

func (s *TweenSet) group(kind string, children []Tween, opts []TweenOption) (Tween, error) {
	for _, c := range children {
		if err := c.checkLive(s); err != nil {
			return Tween{}, err
		}
		if c.n.inGroup || c.n.started {
			return Tween{}, fmt.Errorf("%w: a started tween or one already in a group cannot join", ErrTween)
		}
		if c.n.plays == 0 {
			return Tween{}, fmt.Errorf("%w: a tween that repeats forever cannot join a group", ErrTween)
		}
	}
	t, err := s.add(kind, 0, opts)
	if err != nil {
		return t, err
	}
	for _, c := range children {
		t.n.children = append(t.n.children, c.n)
		c.n.inGroup = true
	}
	s.dropChildren()
	return t, nil
}

// dropChildren removes group members from the top-level list: only the
// group runs and is listed.
func (s *TweenSet) dropChildren() {
	out := s.active[:0]
	for _, n := range s.active {
		if !n.inGroup {
			out = append(out, n)
		}
	}
	for i := len(out); i < len(s.active); i++ {
		s.active[i] = nil
	}
	s.active = out
}

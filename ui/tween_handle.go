package ui

import (
	"fmt"
	"math"
)

// Tween is a handle to one tween of a [TweenSet]. It is a small comparable
// value; copies refer to the same tween. Once the tween ends or is
// cancelled the handle goes dead: queries answer zero and controls return
// [ErrTween]. The zero Tween is dead.
type Tween struct {
	set *TweenSet
	n   *tweenNode
	id  int64
}

func (t Tween) live() bool { return t.n != nil && t.n.id == t.id && !t.n.done }

func (t Tween) checkLive(s *TweenSet) error {
	if !t.live() || (s != nil && t.set != s) {
		return fmt.Errorf("%w: the tween has finished, was cancelled, or belongs to another set", ErrTween)
	}
	return nil
}

// control checks that a handle may be controlled: live and not a member of a
// group.
func (t Tween) control() error {
	if err := t.checkLive(nil); err != nil {
		return err
	}
	if t.n.inGroup {
		return fmt.Errorf("%w: a member of a group is controlled through the group", ErrTween)
	}
	return nil
}

// IsActive reports whether the tween is still running (paused counts).
func (t Tween) IsActive() bool { return t.live() }

// Elapsed returns the seconds played so far, delay included; 0 once dead.
func (t Tween) Elapsed() float64 {
	if !t.live() {
		return 0
	}
	return t.n.elapsed
}

// TotalDuration returns delay plus all plays in seconds, +Inf when repeating
// forever; 0 once dead.
func (t Tween) TotalDuration() float64 {
	if !t.live() {
		return 0
	}
	return t.n.total()
}

// Progress returns Elapsed/TotalDuration, 0 when the duration is infinite or
// the tween is dead.
func (t Tween) Progress() float64 {
	if !t.live() {
		return 0
	}
	total := t.n.total()
	if math.IsInf(total, 1) || total == 0 {
		return 0
	}
	return t.n.elapsed / total
}

// Pause stops the tween's clock until [Tween.Resume].
func (t Tween) Pause() error {
	if err := t.control(); err != nil {
		return err
	}
	t.n.paused = true
	return nil
}

// Resume continues a paused tween.
func (t Tween) Resume() error {
	if err := t.control(); err != nil {
		return err
	}
	t.n.paused = false
	return nil
}

// Cancel stops the tween where it is. Values stay and the completion
// callback does not run.
func (t Tween) Cancel() error {
	if err := t.control(); err != nil {
		return err
	}
	t.n.kill()
	t.set.dropDead()
	return nil
}

// Complete jumps to the end, applying the final value and calling the
// completion callback. A tween that repeats forever returns [ErrTween].
func (t Tween) Complete() error {
	if err := t.control(); err != nil {
		return err
	}
	if t.n.plays == 0 {
		return fmt.Errorf("%w: a tween that repeats forever never completes", ErrTween)
	}
	t.n.setElapsed(t.n.total())
	t.n.kill()
	t.set.dropDead()
	return nil
}

// Seek moves the tween to the given time in seconds, delay included,
// applying the value there. Seeking to the end completes it.
func (t Tween) Seek(seconds float64) error {
	if err := t.control(); err != nil {
		return err
	}
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return argErr("seek to %g seconds", seconds)
	}
	t.n.setElapsed(seconds)
	if t.n.elapsed >= t.n.total() {
		t.n.kill()
		t.set.dropDead()
	}
	return nil
}

func (s *TweenSet) dropDead() { s.compact() }

func (t Tween) configurable() error { return t.checkLive(nil) }

// SetDelay waits seconds before the tween starts. A negative delay returns
// [ErrInvalidArgument].
func (t Tween) SetDelay(seconds float64) error {
	if err := t.configurable(); err != nil {
		return err
	}
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return argErr("delay %g seconds", seconds)
	}
	t.n.delay = seconds
	return nil
}

// SetEase sets the easing of each play. The default is linear.
func (t Tween) SetEase(e Easing) {
	if t.live() {
		t.n.ease = e
	}
}

// SetEaseText is SetEase with CSS easing text; bad text returns
// [ErrInvalidArgument].
func (t Tween) SetEaseText(text string) error {
	if err := t.configurable(); err != nil {
		return err
	}
	e, err := ParseEasing(text)
	if err != nil {
		return err
	}
	t.n.ease = e
	return nil
}

// SetRepeat plays the tween plays times (at least 1); with yoyo every other
// play runs backwards.
func (t Tween) SetRepeat(plays int, yoyo bool) error {
	if err := t.configurable(); err != nil {
		return err
	}
	if plays < 1 {
		return argErr("repeat %d plays; need at least 1", plays)
	}
	t.n.plays, t.n.yoyo = plays, yoyo
	return nil
}

// SetRepeatForever plays the tween until cancelled. It applies to top-level
// tweens only; a member of a group returns [ErrTween].
func (t Tween) SetRepeatForever(yoyo bool) error {
	if err := t.control(); err != nil {
		return err
	}
	t.n.plays, t.n.yoyo = 0, yoyo
	return nil
}

// SetName names the tween in [TweenSet.Snapshot].
func (t Tween) SetName(name string) {
	if t.live() {
		t.n.name = name
	}
}

// OnComplete sets the function called once when the tween reaches its end,
// replacing an earlier one.
func (t Tween) OnComplete(fn func()) {
	if t.live() {
		t.n.onDone = fn
	}
}

// Add appends a child to a group. The child follows the rules of
// [TweenSet.Sequence]; a handle that is not a group returns [ErrTween].
func (t Tween) Add(child Tween) error {
	if err := t.control(); err != nil {
		return err
	}
	if !t.n.isGroup() {
		return fmt.Errorf("%w: only a sequence or parallel group takes children", ErrTween)
	}
	if err := child.checkLive(t.set); err != nil {
		return err
	}
	if child.n.inGroup || child.n.started || child.n.plays == 0 || child.n == t.n {
		return fmt.Errorf("%w: the tween cannot join this group", ErrTween)
	}
	t.n.children = append(t.n.children, child.n)
	child.n.inGroup = true
	t.set.dropChildren()
	return nil
}

package oneui

import (
	"context"
	"sort"
	"sync"
	"time"
)

// ManualScheduler is a [Scheduler] whose clock only moves when a test says so.
// Nothing runs until [ManualScheduler.Advance]. It is for one goroutine.
type ManualScheduler struct {
	now  time.Duration
	seq  uint64
	jobs []*manualJob
}

type manualJob struct {
	due       time.Duration
	seq       uint64
	fn        func()
	cancelled bool
	ran       bool
}

// Schedule implements [Scheduler].
func (m *ManualScheduler) Schedule(delay time.Duration, fn func()) *Timer {
	if delay < 0 {
		delay = 0
	}
	m.seq++
	j := &manualJob{due: m.now + delay, seq: m.seq, fn: fn}
	m.jobs = append(m.jobs, j)
	return NewTimer(func() bool {
		if j.cancelled || j.ran {
			return false
		}
		j.cancelled = true
		return true
	})
}

// Now returns the scheduler's clock, starting at zero.
func (m *ManualScheduler) Now() time.Duration { return m.now }

// Pending returns the number of scheduled callbacks that have neither run nor
// been cancelled.
func (m *ManualScheduler) Pending() int {
	n := 0
	for _, j := range m.jobs {
		if !j.cancelled {
			n++
		}
	}
	return n
}

// Advance moves the clock forward by d, running what falls due in order of due
// time (ties in the order scheduled). Each callback runs with the clock at its
// own due time, so work it schedules is measured from there.
func (m *ManualScheduler) Advance(d time.Duration) {
	target := m.now + d
	for {
		sort.SliceStable(m.jobs, func(i, k int) bool {
			a, b := m.jobs[i], m.jobs[k]
			if a.due != b.due {
				return a.due < b.due
			}
			return a.seq < b.seq
		})
		for len(m.jobs) > 0 && m.jobs[0].cancelled {
			m.jobs = m.jobs[1:]
		}
		if len(m.jobs) == 0 || m.jobs[0].due > target {
			break
		}
		j := m.jobs[0]
		m.jobs = m.jobs[1:]
		if j.due > m.now {
			m.now = j.due
		}
		j.ran = true
		j.fn()
	}
	m.now = target
}

// Loop is a single-goroutine event loop and a real-time [Scheduler]: the
// goroutine that calls [Loop.Run] executes every posted function and every due
// timer, one at a time, so a [Context] used only from there needs no locks.
// Post, Schedule, Stop and the Stop of the timers Schedule returns are safe
// from any goroutine. Create a loop with [NewLoop]: the zero Loop is not
// usable.
type Loop struct {
	mu     sync.Mutex
	queue  []func()
	wake   chan struct{}
	closed bool
}

// NewLoop returns a loop; call Run to start it.
func NewLoop() *Loop { return &Loop{wake: make(chan struct{}, 1)} }

// Post queues fn to run on the loop's goroutine. It reports false when the
// loop is closed (Stop was called or Run's context ended), in which case fn
// will never run.
func (l *Loop) Post(fn func()) bool {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return false
	}
	l.queue = append(l.queue, fn)
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return true
}

// Schedule implements [Scheduler] with real time. The callback runs on the
// loop's goroutine; the returned timer's Stop reports whether it prevented
// that.
func (l *Loop) Schedule(delay time.Duration, fn func()) *Timer {
	var mu sync.Mutex
	const (
		pending = iota
		stopped
		ran
	)
	state := pending
	t := time.AfterFunc(delay, func() {
		l.Post(func() {
			mu.Lock()
			s := state
			if s == pending {
				state = ran
			}
			mu.Unlock()
			if s == pending {
				fn()
			}
		})
	})
	return NewTimer(func() bool {
		mu.Lock()
		s := state
		if s == pending {
			state = stopped
		}
		mu.Unlock()
		t.Stop()
		return s == pending
	})
}

// Run executes posted functions until ctx is done or [Loop.Stop] is called,
// then returns ctx's error (nil after Stop). The loop sleeps while idle.
func (l *Loop) Run(ctx context.Context) error {
	for {
		l.mu.Lock()
		batch := l.queue
		l.queue = nil
		closed := l.closed
		l.mu.Unlock()
		for _, fn := range batch {
			fn()
		}
		if closed {
			return nil
		}
		if len(batch) > 0 {
			continue
		}
		select {
		case <-l.wake:
		case <-ctx.Done():
			l.Stop()
			return ctx.Err()
		}
	}
}

// Stop makes Run return after the functions already queued have run. Posts
// after Stop are refused. It is the way to end the loop from inside a posted
// function; from outside, cancel the context passed to Run.
func (l *Loop) Stop() {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

package oneui_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/rt"
)

func TestListenersAreRefCountedPerNodeAndType(t *testing.T) {
	d, ctx := newDoc(t)
	n := ctx.CreateElement("button")
	ctx.Insert(oneui.Root, n, 0)
	calls := 0
	l1 := ctx.AddListener(n, "click", func(*oneui.Event) { calls++ })
	l2 := ctx.AddListener(n, "click", func(*oneui.Event) { calls += 10 })
	count := func(k changeset.Kind) (c int) {
		for _, cs := range d.Commits() {
			for _, ch := range cs.Changes {
				if ch.Kind == k {
					c++
				}
			}
		}
		return
	}
	if count(changeset.AddListener) != 1 {
		t.Fatalf("the sink was told %d times", count(changeset.AddListener))
	}
	_ = d.Click("button")
	if calls != 11 {
		t.Fatalf("calls = %d", calls)
	}
	l1.Remove()
	if count(changeset.RemoveListener) != 0 {
		t.Fatal("told too early")
	}
	l2.Remove()
	l2.Remove() // a second removal is harmless
	if count(changeset.RemoveListener) != 1 {
		t.Fatalf("RemoveListener sent %d times", count(changeset.RemoveListener))
	}
	_ = d.Click("button")
	if calls != 11 {
		t.Fatal("a removed handler ran")
	}
	// Removing the node drops its listeners without telling the sink about each.
	l3 := ctx.AddListener(n, "keydown", func(*oneui.Event) {})
	ctx.Remove(n)
	l3.Remove()
	if count(changeset.RemoveListener) != 1 {
		t.Fatal("RemoveListener sent for a removed node")
	}
	ctx.Remove(n) // already gone: nothing is sent
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestEventWithNoListenerIsReported(t *testing.T) {
	var got []error
	d := dom.New()
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { got = append(got, e) }))
	ctx.Dispatch(2, &oneui.Event{Type: "click"})
	if len(got) != 1 || !strings.Contains(got[0].Error(), "no listener") {
		t.Fatalf("diagnostics: %v", got)
	}
}

func TestTimersWithManualScheduler(t *testing.T) {
	d := dom.New()
	sched := &oneui.ManualScheduler{}
	ctx := oneui.New(d, oneui.WithScheduler(sched))
	var log []string
	ms := time.Millisecond
	mustT := func(tm *oneui.Timer, err error) *oneui.Timer {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	mustT(ctx.SetTimeout(30*ms, func() { log = append(log, "b") }))
	mustT(ctx.SetTimeout(10*ms, func() { log = append(log, "a") }))
	mustT(ctx.SetTimeout(10*ms, func() { log = append(log, "c") }))
	iv := mustT(ctx.SetInterval(25*ms, func() { log = append(log, "i") }))
	cancelled := mustT(ctx.SetTimeout(5*ms, func() { log = append(log, "never") }))
	cancelled.Stop()
	if sched.Pending() != 4 {
		t.Fatalf("pending %d", sched.Pending())
	}
	sched.Advance(9 * ms)
	if len(log) != 0 {
		t.Fatalf("ran early: %v", log)
	}
	sched.Advance(1 * ms)
	sched.Advance(15 * ms) // interval at 25
	sched.Advance(5 * ms)  // b at 30
	sched.Advance(45 * ms) // interval at 50 and 75
	if got := strings.Join(log, ""); got != "acibii" {
		t.Fatalf("order %q", got)
	}
	iv.Stop()
	iv.Stop()
	sched.Advance(time.Second)
	if sched.Pending() != 0 || strings.Join(log, "") != "acibii" {
		t.Fatalf("after Stop: pending %d, log %v", sched.Pending(), log)
	}
	if sched.Now() != 10*ms+15*ms+5*ms+45*ms+time.Second {
		t.Fatalf("now = %v", sched.Now())
	}
	// A timer callback is one batch: its two state changes make one commit.
	c := &counter{}
	_ = ctx.Mount(c)
	n := len(d.Commits())
	mustT(ctx.SetTimeout(ms, func() { c.SetCount(1); c.SetCount(2) }))
	sched.Advance(ms)
	if len(d.Commits())-n != 1 || c.Count() != 2 {
		t.Fatalf("commits %d count %d", len(d.Commits())-n, c.Count())
	}
	// An interval may stop itself from inside its callback.
	runs := 0
	var self *oneui.Timer
	self = mustT(ctx.SetInterval(ms, func() {
		runs++
		if runs == 3 {
			self.Stop()
		}
	}))
	sched.Advance(10 * ms)
	if runs != 3 {
		t.Fatalf("interval ran %d times", runs)
	}
}

func TestTimersNeedAScheduler(t *testing.T) {
	_, ctx := newDoc(t)
	if _, err := ctx.SetTimeout(time.Second, func() {}); !errors.Is(err, oneui.ErrNoScheduler) || !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("err = %v", err)
	}
}

func TestComponentTimersStopOnUnmount(t *testing.T) {
	d := dom.New()
	sched := &oneui.ManualScheduler{}
	ctx := oneui.New(d, oneui.WithScheduler(sched))
	c := &counter{}
	_ = ctx.Mount(c)
	if _, err := c.SetInterval(time.Millisecond, func() { c.SetCount(c.Count() + 1) }); err != nil {
		t.Fatal(err)
	}
	sched.Advance(3 * time.Millisecond)
	if c.Count() != 3 {
		t.Fatalf("count %d", c.Count())
	}
	_ = ctx.Unmount(c)
	if sched.Pending() != 0 {
		t.Fatal("the interval survived unmount")
	}
}

type parent struct {
	oneui.Base
	kids []*counter
	log  *[]string
}

func (p *parent) Build(par, before oneui.NodeID) {
	ctx := p.Context()
	box := ctx.CreateElement("div")
	for i := 0; i < 2; i++ {
		k := &counter{}
		p.kids = append(p.kids, k)
		if err := p.Mount(box, k, oneui.Append); err != nil {
			panic(err)
		}
	}
	ctx.Insert(par, box, before)
	p.Adopt(box)
}
func (p *parent) Update(uint64) {}
func (p *parent) OnDisposed()   { *p.log = append(*p.log, "parent") }

func TestChildComponentsAreDisposedWithTheirParent(t *testing.T) {
	d, ctx := newDoc(t)
	var log []string
	p := &parent{log: &log}
	_ = ctx.Mount(p)
	if got := strings.Count(d.HTML(), "<button"); got != 2 {
		t.Fatalf("%d kids: %s", got, d.HTML())
	}
	// A child unmounted on its own leaves the other one.
	if err := p.Unmount(p.kids[0]); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(d.HTML(), "<button"); got != 1 {
		t.Fatalf("%d kids after one unmount: %s", got, d.HTML())
	}
	_ = ctx.Unmount(p)
	if d.HTML() != "" || d.Len() != 1 {
		t.Fatalf("html %q, %d nodes", d.HTML(), d.Len())
	}
	if strings.Join(log, ",") != "parent" {
		t.Fatalf("dispose log %v", log)
	}
	if p.kids[1].IsMounted() {
		t.Fatal("child still mounted")
	}
}

func TestMountErrors(t *testing.T) {
	_, ctx := newDoc(t)
	if err := ctx.Mount(nil); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatal(err)
	}
	c := &counter{}
	_ = ctx.Mount(c)
	if err := ctx.Mount(c); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("second mount: %v", err)
	}
	var loose counter
	if err := loose.Mount(oneui.Root, &counter{}, oneui.Append); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("mount child of an unmounted parent: %v", err)
	}
	if _, err := loose.SetTimeout(time.Second, func() {}); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatal(err)
	}
	other := oneui.New(dom.New())
	if err := other.Unmount(c); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("unmount in another context: %v", err)
	}
}

func TestQueriesCommitFirstAndGuardReentrancy(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	if err := d.SetBox("button", changeset.Rect{X: 1, Y: 2, W: 3, H: 4}); err != nil {
		t.Fatal(err)
	}
	var seenInBatch string
	ctx.Batch(func() {
		c.SetCount(5)
		// Inside a batch the state change has not been written; a query forces it out first.
		if _, ok, err := ctx.Rect(2); err != nil || !ok {
			t.Fatalf("rect: %v %v", ok, err)
		}
		seenInBatch = d.HTML()
	})
	if !strings.Contains(seenInBatch, "Clicked 5") {
		t.Fatalf("query did not commit first: %s", seenInBatch)
	}
	// From inside Build or Update a query is refused.
	r := &reentrant{}
	_ = ctx.Mount(r)
	if !errors.Is(r.buildErr, oneui.ErrReentrant) || !errors.Is(r.buildErr, oneui.ErrInvalidOperation) {
		t.Fatalf("query in Build: %v", r.buildErr)
	}
	r.Invalidate(0)
	if !errors.Is(r.updateErr, oneui.ErrReentrant) {
		t.Fatalf("query in Update: %v", r.updateErr)
	}
	// With no queries the answer is ErrNoQueries.
	ctx.SetQueries(nil)
	if _, err := ctx.ViewportSize(); !errors.Is(err, oneui.ErrNoQueries) {
		t.Fatalf("no queries: %v", err)
	}
}

type reentrant struct {
	oneui.Base
	buildErr, updateErr error
}

func (r *reentrant) Build(par, before oneui.NodeID) {
	_, _, r.buildErr = r.Context().Rect(par)
}
func (r *reentrant) Update(uint64) { _, r.updateErr = r.Context().ViewportSize() }

func TestCommitFromAfterCommitCallback(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	_ = d.SetBox("button", changeset.Rect{W: 7})
	var rect changeset.Rect
	var err error
	ctx.AfterCommit(func() {
		c.SetCount(1)
		rect, _, err = ctx.Rect(2)
	})
	ctx.Batch(func() {})
	if err != nil || rect.W != 7 || !strings.Contains(d.HTML(), "Clicked 1") {
		t.Fatalf("%v %+v %s", err, rect, d.HTML())
	}
}

func TestRefs(t *testing.T) {
	d, ctx := newDoc(t)
	var r oneui.ElementRef
	if err := r.Focus(); !errors.Is(err, oneui.ErrUnbound) || !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("unbound: %v", err)
	}
	n := ctx.CreateElement("input")
	ctx.Insert(oneui.Root, n, 0)
	r.Bind(ctx, n)
	if !r.IsBound() || r.Node() != n {
		t.Fatal("bind")
	}
	if err := r.Focus(); err != nil {
		t.Fatal(err)
	}
	if d.ActiveElement() != n {
		t.Fatal("Ref.Focus did not focus")
	}
	if err := r.SetScrollTop(40); err != nil {
		t.Fatal(err)
	}
	last := d.Commits()[len(d.Commits())-1].Changes[0]
	if last.Kind != changeset.ScrollTo || last.Name != "" || last.Value != "40" {
		t.Fatalf("SetScrollTop sent %+v", last)
	}
	if err := r.ScrollBy(-1, 2.5, oneui.BehaviorSmooth); err != nil {
		t.Fatal(err)
	}
	last = d.Commits()[len(d.Commits())-1].Changes[0]
	if last.Kind != changeset.ScrollBy || last.Name != "-1" || last.Value != "2.5" || last.Behavior() != changeset.BehaviorSmooth {
		t.Fatalf("ScrollBy sent %+v", last)
	}
	ctx.Remove(n)
	if r.IsBound() {
		t.Fatal("still bound after removal")
	}
	if _, _, err := r.Rect(); !errors.Is(err, oneui.ErrUnbound) {
		t.Fatalf("after removal: %v", err)
	}
}

func TestSinkErrorsAreReportedNotLost(t *testing.T) {
	d := dom.New()
	var diag []error
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { diag = append(diag, e) }))
	ctx.SetText(99, "x") // an unknown node
	if err := ctx.Err(); !errors.Is(err, changeset.ErrChangeSet) {
		t.Fatalf("Err = %v", err)
	}
	if len(diag) != 1 || ctx.Err() != nil {
		t.Fatalf("diag %v, Err after read %v", diag, ctx.Err())
	}
}

func TestEventsRaisedWhileApplyingAreDeliveredAfter(t *testing.T) {
	d, ctx := newDoc(t)
	n := ctx.CreateElement("input")
	ctx.Insert(oneui.Root, n, 0)
	var order []string
	ctx.AddListener(n, "focus", func(*oneui.Event) {
		order = append(order, "handler")
		// The handler runs in its own batch, after the set that focused the node was applied.
		ctx.SetAttribute(n, "data-focused", "1")
	})
	ctx.Batch(func() { ctx.Focus(n) })
	order = append(order, "after")
	if strings.Join(order, ",") != "handler,after" {
		t.Fatalf("order %v", order)
	}
	if !strings.Contains(d.HTML(), `data-focused="1"`) {
		t.Fatal(d.HTML())
	}
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestRunawayUpdatesAreCutOff(t *testing.T) {
	d := dom.New()
	var diag []error
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { diag = append(diag, e) }))
	r := &runaway{}
	_ = ctx.Mount(r)
	r.Invalidate(0)
	if len(diag) == 0 || !strings.Contains(diag[0].Error(), "did not settle") {
		t.Fatalf("diag %v", diag)
	}
}

type runaway struct{ oneui.Base }

func (r *runaway) Build(par, before oneui.NodeID) {}
func (r *runaway) Update(uint64)                  { r.Invalidate(0) }

func TestHandlerPanicLeavesTheContextUsable(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	n := ctx.CreateElement("i")
	ctx.Insert(oneui.Root, n, 0)
	ctx.AddListener(n, "click", func(*oneui.Event) { panic("handler bug") })
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the user's panic was swallowed")
			}
		}()
		_ = d.Click("i")
	}()
	c.SetCount(4)
	if !strings.Contains(d.HTML(), "Clicked 4") {
		t.Fatalf("context unusable after a panic: %s", d.HTML())
	}
}

func TestSourceLocations(t *testing.T) {
	_, ctx := newDoc(t)
	n := ctx.CreateElement("p")
	ctx.NoteSource(n, oneui.SourceLocation{File: "A.html", Line: 3, Col: 5})
	if l, ok := ctx.Source(n); !ok || l.Line != 3 {
		t.Fatal("source")
	}
	ctx.Remove(n)
	if _, ok := ctx.Source(n); ok {
		t.Fatal("source kept after removal")
	}
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{
		{nil, ""}, {"s", "s"}, {true, "true"}, {false, "false"}, {42, "42"}, {int8(-3), "-3"}, {int64(1) << 40, "1099511627776"}, {uint16(7), "7"},
		{1.5, "1.5"}, {float32(0.1), "0.1"}, {100.0, "100"}, {1e21, "1e+21"}, {errors.New("e"), "e"}, {time.Second, "1s"}, {[]int{1, 2}, "[1 2]"},
	} {
		if got := rt.Format(tc.in); got != tc.want {
			t.Errorf("Format(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStableRows(t *testing.T) {
	for _, tc := range []struct {
		in   []int
		want int
	}{
		{nil, 0}, {[]int{0, 1, 2}, 3}, {[]int{2, 1, 0}, 1}, {[]int{1, 2, -1, 0, 3}, 3}, {[]int{-1, -1}, 0}, {[]int{3, 0, 1, 2}, 3},
	} {
		got := 0
		st := oneui.StableRows(tc.in)
		var prev = -1
		for i, s := range st {
			if s {
				got++
				if tc.in[i] <= prev {
					t.Errorf("%v: stable run not increasing", tc.in)
				}
				prev = tc.in[i]
			}
		}
		if got != tc.want {
			t.Errorf("%v: %d stable, want %d", tc.in, got, tc.want)
		}
	}
}

// rowList is what generated code does for <template each key>: a ul with keyed li rows.
type rowList struct {
	oneui.Base
	ul   oneui.NodeID
	rows *oneui.Rows[int, oneui.NodeID]
	keys []int
}

func (r *rowList) Build(parent, before oneui.NodeID) {
	ctx := r.Context()
	r.ul = ctx.CreateElement("ul")
	r.rows = oneui.NewRows(oneui.RowOps[int, oneui.NodeID]{
		Create: func(i, k int, before oneui.NodeID) oneui.NodeID {
			li := ctx.CreateElement("li")
			ctx.SetAttribute(li, "data-k", strconv.Itoa(k))
			ctx.Insert(r.ul, li, before)
			return li
		},
		Move:   func(li oneui.NodeID, before oneui.NodeID) { ctx.Move(r.ul, li, before) },
		Remove: func(li oneui.NodeID) { ctx.Remove(li) },
		First:  func(li oneui.NodeID) oneui.NodeID { return li },
	}, 0)
	_ = r.rows.Sync(r.keys)
	ctx.Insert(parent, r.ul, before)
	r.Adopt(r.ul)
}

func (r *rowList) Update(uint64) { _ = r.rows.Sync(r.keys) }

func (r *rowList) Set(keys []int) { r.keys = keys; r.Invalidate(0) }

func order(d *dom.Document) string {
	var out []string
	ns, _ := d.QueryAll("li")
	for _, n := range ns {
		v, _ := n.Attr("data-k")
		out = append(out, v)
	}
	return strings.Join(out, ",")
}

func TestRowsMinimalMoves(t *testing.T) {
	d, ctx := newDoc(t)
	r := &rowList{keys: []int{1, 2, 3, 4, 5}}
	_ = ctx.Mount(r)
	count := func(k changeset.Kind) (c int) {
		for _, cs := range d.Commits()[len(d.Commits())-1:] {
			for _, ch := range cs.Changes {
				if ch.Kind == k {
					c++
				}
			}
		}
		return
	}
	// Creation goes last to first, each row before the one after it.
	first := d.Commits()[0].Changes
	var made []string
	for _, ch := range first {
		if ch.Kind == changeset.SetAttribute && ch.Name == "data-k" {
			made = append(made, ch.Value)
		}
	}
	if strings.Join(made, "") != "54321" {
		t.Fatalf("creation order %v", made)
	}
	// Moving one row to the front is one Move.
	r.Set([]int{5, 1, 2, 3, 4})
	if order(d) != "5,1,2,3,4" || count(changeset.Move) != 1 || count(changeset.CreateElement) != 0 {
		t.Fatalf("order %s moves %d", order(d), count(changeset.Move))
	}
	// Removal, insertion in the middle and a swap in one update.
	r.Set([]int{5, 9, 2, 1, 4, 7})
	if order(d) != "5,9,2,1,4,7" {
		t.Fatalf("order %s", order(d))
	}
	if count(changeset.Remove) != 1 || count(changeset.CreateElement) != 2 || count(changeset.Move) != 1 {
		t.Fatalf("remove %d create %d move %d", count(changeset.Remove), count(changeset.CreateElement), count(changeset.Move))
	}
	// Reversal needs n-1 moves.
	r.Set([]int{7, 4, 1, 2, 9, 5})
	if order(d) != "7,4,1,2,9,5" || count(changeset.Move) != 5 {
		t.Fatalf("order %s moves %d", order(d), count(changeset.Move))
	}
	r.Set(nil)
	if order(d) != "" || d.Len() != 2 {
		t.Fatalf("clear: %q, %d nodes", order(d), d.Len())
	}
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
	// A duplicate key is an error and changes nothing.
	rows := oneui.NewRows(oneui.RowOps[int, int]{}, 0)
	if err := rows.Sync([]int{1, 1}); !errors.Is(err, oneui.ErrDuplicateKey) {
		t.Fatal(err)
	}
}

func TestLoopRunsPostedWorkAndTimersOnOneGoroutine(t *testing.T) {
	loop := oneui.NewLoop()
	d := dom.New()
	ctx := oneui.New(d, oneui.WithScheduler(loop))
	d.SetDispatcher(ctx)
	c := &counter{}
	done := make(chan struct{})
	go func() {
		loop.Post(func() { _ = ctx.Mount(c) })
		loop.Post(func() {
			if _, err := ctx.SetTimeout(5*time.Millisecond, func() { c.SetCount(2); loop.Stop() }); err != nil {
				t.Error(err)
			}
		})
	}()
	go func() {
		defer close(done)
		if err := loop.Run(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not run the timer")
	}
	if !strings.Contains(d.HTML(), "Clicked 2") {
		t.Fatal(d.HTML())
	}
	if loop.Post(func() {}) {
		t.Fatal("Post after Stop returned true")
	}
	// Context cancellation stops Run.
	l2 := oneui.NewLoop()
	cx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l2.Run(cx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run on a cancelled context: %v", err)
	}
	// A cancelled timer never runs.
	l3 := oneui.NewLoop()
	ran := false
	cancelTimer := l3.Schedule(time.Millisecond, func() { ran = true })
	cancelTimer.Stop()
	time.Sleep(20 * time.Millisecond)
	l3.Post(func() { l3.Stop() })
	_ = l3.Run(context.Background())
	if ran {
		t.Fatal("cancelled timer ran")
	}
}

func TestLargeChurnReleasesNodeTracking(t *testing.T) {
	_, ctx := newDoc(t)
	for i := 0; i < 5000; i++ {
		ctx.Batch(func() {
			n := ctx.CreateElement("i")
			ctx.Insert(oneui.Root, n, oneui.Append)
			ctx.Remove(n)
		})
	}
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkMount(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		d := dom.New()
		ctx := oneui.New(d)
		for i := 0; i < 100; i++ {
			if err := ctx.Mount(&counter{count: i}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkUpdate(b *testing.B) {
	d := dom.New()
	ctx := oneui.New(d)
	c := &counter{}
	_ = ctx.Mount(c)
	d.ClearCommits()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		c.SetCount(i)
		if i%1000 == 0 {
			d.ClearCommits()
		}
	}
	if !strings.Contains(d.HTML(), fmt.Sprint("Clicked ", i)) {
		b.Fatal(d.HTML())
	}
}

func BenchmarkUpdateNoSink(b *testing.B) {
	ctx := oneui.New(discard{})
	c := &counter{}
	_ = ctx.Mount(c)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		c.SetCount(i)
	}
}

type discard struct{}

func (discard) Apply(changeset.ChangeSet) error { return nil }

func BenchmarkRowsReorder(b *testing.B) {
	d, ctx := newDoc(b)
	r := &rowList{}
	for i := 0; i < 1000; i++ {
		r.keys = append(r.keys, i)
	}
	_ = ctx.Mount(r)
	b.ReportAllocs()
	rot := 0
	for b.Loop() {
		rot++
		keys := make([]int, 1000)
		for i := range keys {
			keys[i] = (i + rot) % 1000
		}
		r.Set(keys)
		if rot%50 == 0 {
			d.ClearCommits()
		}
	}
}

func BenchmarkDispatchClick(b *testing.B) {
	d, ctx := newDoc(b)
	c := &counter{}
	_ = ctx.Mount(c)
	btn, _ := d.Query("button")
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		btn.Click()
		i++
		if i%1000 == 0 {
			d.ClearCommits()
		}
	}
}

func BenchmarkQuery(b *testing.B) {
	d, ctx := newDoc(b)
	for i := 0; i < 200; i++ {
		_ = ctx.Mount(&counter{count: i})
	}
	b.ReportAllocs()
	for b.Loop() {
		ns, err := d.QueryAll("button.btn")
		if err != nil || len(ns) != 200 {
			b.Fatal(err, len(ns))
		}
	}
}

// A second document fed from the stream, through each encoding, ends where the
// first one is: the stream alone carries the whole document.
func TestStreamsReproduceTheDocumentThroughBothEncodings(t *testing.T) {
	d, ctx := newDoc(t)
	r := &rowList{keys: []int{1, 2, 3}}
	c := &counter{}
	_ = ctx.Mount(r)
	_ = ctx.Mount(c)
	for _, keys := range [][]int{{3, 2, 1}, {3, 4, 1, 5}, {}, {7}} {
		r.Set(keys)
		c.SetCount(c.Count() + 1)
	}
	_ = d.Click("button")
	svg := ctx.CreateElementNS(changeset.SVGNamespace, "linearGradient")
	ctx.SetAttribute(svg, "viewBox", "0 0 1 1")
	ctx.Insert(oneui.Root, svg, 0)
	ctx.Focus(svg)
	ctx.AddStyleSheet("k", "p { color: red }")
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
	for name, via := range map[string]func(changeset.ChangeSet) (changeset.ChangeSet, error){
		"json": func(cs changeset.ChangeSet) (changeset.ChangeSet, error) {
			return changeset.DecodeJSON(cs.AppendJSON(nil), changeset.Limits{})
		},
		"binary": func(cs changeset.ChangeSet) (changeset.ChangeSet, error) {
			return changeset.DecodeBinary(cs.AppendBinary(nil), changeset.Limits{})
		},
	} {
		copyDoc := dom.New()
		for _, cs := range d.Commits() {
			back, err := via(cs)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if err := copyDoc.Apply(back); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if copyDoc.HTML() != d.HTML() {
			t.Fatalf("%s: replayed document differs\n%s\n%s", name, copyDoc.HTML(), d.HTML())
		}
	}
}

type hooks struct {
	oneui.Base
	log *[]string
}

func (h *hooks) Build(par, before oneui.NodeID) {
	h.SetRuntime(42)
	h.AtDispose(func() { *h.log = append(*h.log, "atdispose") })
	h.AtDispose(func() { *h.log = append(*h.log, "second") })
}
func (h *hooks) Update(uint64) {}
func (h *hooks) OnDisposed()   { *h.log = append(*h.log, "disposed") }

func TestRuntimeSlotAtDisposeAndReport(t *testing.T) {
	_, ctx := newDoc(t)
	var log []string
	h := &hooks{log: &log}
	_ = ctx.Mount(h)
	if h.Runtime() != 42 {
		t.Fatal("aux")
	}
	_ = ctx.Unmount(h)
	if strings.Join(log, ",") != "atdispose,second,disposed" {
		t.Fatalf("log %v", log)
	}
	ctx.Report(errors.New("boom"))
	if err := ctx.Err(); err == nil || err.Error() != "boom" {
		t.Fatal(err)
	}
}

// Stop reports whether it prevented the call, like time.Timer.Stop.
func TestTimerStopReportsWhetherItStopped(t *testing.T) {
	_, ctx := newDoc(t)
	clock := &oneui.ManualScheduler{}
	ctx.SetScheduler(clock)
	mustT := func(tm *oneui.Timer, err error) *oneui.Timer {
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	fired := mustT(ctx.SetTimeout(time.Second, func() {}))
	clock.Advance(2 * time.Second)
	if fired.Stop() {
		t.Error("Stop after the timeout fired reported true")
	}
	pending := mustT(ctx.SetTimeout(time.Second, func() { t.Error("stopped timer ran") }))
	if !pending.Stop() || pending.Stop() {
		t.Error("Stop on a pending timer: want true then false")
	}
	clock.Advance(2 * time.Second)
	var nilTimer *oneui.Timer
	if nilTimer.Stop() {
		t.Error("nil Timer.Stop reported true")
	}
}

// One click that reaches handlers on several nodes of the path changes state
// together and goes out as one change set.
func TestClickBubblingIsOneChangeSet(t *testing.T) {
	d, ctx := newDoc(t)
	c := &counter{}
	_ = ctx.Mount(c)
	outer := ctx.CreateElement("div")
	inner := ctx.CreateElement("button")
	ctx.Insert(outer, inner, oneui.Append)
	ctx.Insert(oneui.Root, outer, oneui.Append)
	ctx.AddListener(outer, "click", func(*oneui.Event) { c.SetCount(c.Count() + 10) })
	ctx.AddListener(inner, "click", func(*oneui.Event) { c.SetCount(c.Count() + 1) })
	before := len(d.Commits())
	if err := d.Click("div button"); err != nil {
		t.Fatal(err)
	}
	if got := len(d.Commits()) - before; got != 1 {
		t.Fatalf("a click reaching two handlers made %d change sets, want 1", got)
	}
	if c.Count() != 11 {
		t.Fatalf("count %d", c.Count())
	}
}

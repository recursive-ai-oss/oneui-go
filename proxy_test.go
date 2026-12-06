package oneui_test

import (
	"errors"
	"fmt"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/proxy"
)

// player is the host's side of the <x-player> element of examples/proxy: it
// hands each element one proxy.
type player struct {
	proxies map[oneui.NodeID]*proxy.PlayerProxy
}

func (h *player) ElementProxy(node oneui.NodeID, tag string) (any, error) {
	if tag != "x-player" {
		return nil, fmt.Errorf("no proxy for <%s>", tag)
	}
	p, ok := h.proxies[node]
	if !ok {
		p = &proxy.PlayerProxy{}
		h.proxies[node] = p
	}
	return p, nil
}

// A Signal is an event of an element proxy: the host raises it and the
// handlers run in the order they subscribed.
func ExampleSignal() {
	var ended oneui.Signal[string]
	stop := ended.Subscribe(func(s string) { fmt.Println("first:", s) })
	ended.Subscribe(func(s string) { fmt.Println("second:", s) })
	ended.Raise("a.mp4")
	stop()
	ended.Raise("b.mp4")
	// An event without an argument uses struct{}.
	var tick oneui.Signal[struct{}]
	tick.Subscribe(func(struct{}) { fmt.Println("tick") })
	tick.Raise(struct{}{})
	// Output:
	// first: a.mp4
	// second: a.mp4
	// second: b.mp4
	// tick
}

// An ElementProxyHost supplies the proxy of a custom element; the context asks
// it after the commit that created the element has been applied.
func ExampleElementProxyHost() {
	doc := dom.New()
	ctx := oneui.New(doc, oneui.WithElementProxies(&player{proxies: map[oneui.NodeID]*proxy.PlayerProxy{}}))
	fmt.Println(ctx.Mount(&proxy.Page{Source: "a.mp4"}))
	// Output: <nil>
}

// A ProxyRef is unbound until the element exists and its proxy has been given;
// then it reaches the element's typed proxy.
func ExampleProxyRef() {
	page := &proxy.Page{}
	_, err := page.Player.Proxy()
	fmt.Println(err == oneui.ErrUnbound)

	ctx := oneui.New(dom.New(), oneui.WithElementProxies(&player{proxies: map[oneui.NodeID]*proxy.PlayerProxy{}}))
	if err := ctx.Mount(page); err != nil {
		fmt.Println(err)
		return
	}
	p, err := page.Player.Proxy()
	fmt.Println(p != nil, err)
	// Output:
	// true
	// true <nil>
}

// A mount whose element cannot get its proxy returns a *MountError, and the
// component is mounted anyway.
func ExampleMountError() {
	doc := dom.New()
	ctx := oneui.New(doc) // no ElementProxyHost
	err := ctx.Mount(&proxy.Page{})
	var me *oneui.MountError
	fmt.Println(errors.As(err, &me), errors.Is(err, oneui.ErrNoProxyHost))
	fmt.Println(me.Tag, doc.Len() > 1)
	// Output:
	// true true
	// x-player true
}

// SetPropertyBool tells a script host to set a boolean; the change set is
// stamped with protocol version 4 and carries Number 1 or 0.
func ExampleContext_SetPropertyBool() {
	doc := dom.New()
	ctx := oneui.New(doc)
	el := ctx.CreateElement("x-player")
	ctx.Insert(oneui.Root, el, 0)
	ctx.SetPropertyBool(el, "muted", true)
	ctx.Commit()
	last := doc.Commits()[len(doc.Commits())-1]
	c := last.Changes[len(last.Changes)-1]
	fmt.Println(last.Version, c.Name, c.ValueKind, c.Value, c.Number)
	// Output: 4 muted Boolean true 1
}

// note is a row item that says when a row can be skipped.
type note struct {
	ID   int
	Text string
}

// Same reports that nothing a template reads from the item changed.
func (n note) Same(previous note) bool { return n == previous }

var _ oneui.RowItem[note] = note{}

// An item type with a Same method lets an each block skip unchanged rows.
func ExampleRowItem() {
	var item oneui.RowItem[note] = note{1, "a"}
	fmt.Println(item.Same(note{1, "a"}), item.Same(note{1, "b"}))
	// Output: true false
}

// A handler unsubscribed during a Raise does not run later in the same Raise,
// as when one handler disposes the scope that owns another.
func TestSignalSkipsHandlersUnsubscribedDuringRaise(t *testing.T) {
	var s oneui.Signal[int]
	var stop2 func()
	var ran []string
	s.Subscribe(func(int) { ran = append(ran, "a"); stop2() })
	stop2 = s.Subscribe(func(int) { ran = append(ran, "b") })
	s.Subscribe(func(int) { ran = append(ran, "c") })
	s.Raise(1)
	if got := fmt.Sprint(ran); got != "[a c]" {
		t.Fatalf("ran %s, want [a c]", got)
	}
	// A handler subscribed during a Raise waits for the next one.
	ran = nil
	var late oneui.Signal[int]
	late.Subscribe(func(int) { late.Subscribe(func(int) { ran = append(ran, "new") }) })
	late.Raise(1)
	if len(ran) != 0 {
		t.Fatalf("a new subscriber ran in the Raise that added it: %v", ran)
	}
	late.Raise(1)
	if len(ran) != 1 {
		t.Fatalf("the new subscriber did not run on the next Raise: %v", ran)
	}
}

func TestMountErrorUnwrapsToCause(t *testing.T) {
	ctx := oneui.New(dom.New())
	page := &proxy.Page{}
	err := ctx.Mount(page)
	var me *oneui.MountError
	if !errors.As(err, &me) || me.Tag != "x-player" || me.Node == 0 || !errors.Is(err, oneui.ErrNoProxyHost) || !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("Mount = %v", err)
	}
	// The component is mounted: mounting it again says so, and it unmounts.
	if err := ctx.Mount(page); !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("second Mount = %v", err)
	}
	if err := ctx.Unmount(page); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryErrorsFormOneFamily(t *testing.T) {
	r := oneui.NewRegistry()
	_, err1 := r.Create("x-nope")
	err2 := r.Define("x-a", nil)
	err3 := r.Define("bad", func() oneui.Component { return nil })
	for _, err := range []error{err1, err2, err3} {
		if !errors.Is(err, oneui.ErrInvalidArgument) {
			t.Errorf("%v does not wrap ErrInvalidArgument", err)
		}
	}
	if !errors.Is(err1, oneui.ErrNotDefined) || !errors.Is(err2, oneui.ErrNilFactory) || !errors.Is(err3, oneui.ErrInvalidTag) {
		t.Error("a specific sentinel was lost")
	}
}

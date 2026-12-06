//go:build !oneui_reload

package proxy_test

import (
	"errors"
	"fmt"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/proxy"
)

// host gives each element one proxy. A real host also wires the proxy to the element it made, so
// that the element's events raise the proxy's signals.
type host struct {
	proxies map[oneui.NodeID]*proxy.PlayerProxy
}

func (h *host) ElementProxy(node oneui.NodeID, tag string) (any, error) {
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

// A template that uses a typed custom element sends each property with its type, and subscribes its
// handlers to the proxy the host supplies.
func Example() {
	h := &host{proxies: map[oneui.NodeID]*proxy.PlayerProxy{}}
	doc := dom.New()
	ctx := oneui.New(doc, oneui.WithElementProxies(h))
	page := &proxy.Page{Source: "a.mp4", Volume: 3, Theme: proxy.Dark}
	if err := ctx.Mount(page); err != nil {
		fmt.Println(err)
		return
	}
	for _, c := range doc.Commits()[0].Changes {
		if c.Kind == changeset.SetProperty {
			fmt.Printf("%s %s %q number=%v\n", c.Name, c.ValueKind, c.Value, c.Number)
		}
	}
	fmt.Println("protocol", doc.Commits()[0].Version)

	// The element raises its events: the page's handlers run, one change set each.
	p, _ := page.Player.Proxy()
	p.TimeChanged.Raise("0:42")
	p.Ended.Raise(struct{}{})
	n, _ := doc.Query("p")
	fmt.Println(n.TextContent())

	// A state change sends only the property that depends on it.
	page.SetVolume(4)
	last := doc.Commits()[len(doc.Commits())-1]
	fmt.Println(last.Changes[0].Name, last.Changes[0].Value)
	// Output:
	// src Text "a.mp4" number=0
	// volume Number "3" number=3
	// muted Boolean "false" number=0
	// mode Text "Dark" number=0
	// activeTab Text "queue" number=0
	// protocol 4
	// 0:42 / 1
	// volume 4
}

func TestNoHostReportsOnMount(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc)
	err := ctx.Mount(&proxy.Page{})
	if !errors.Is(err, oneui.ErrNoProxyHost) || !errors.Is(err, oneui.ErrInvalidOperation) {
		t.Fatalf("Mount = %v, want ErrNoProxyHost", err)
	}
	// The component stays mounted: its nodes were applied before the proxy was asked for.
	if n, _ := doc.Query("x-player"); n == nil {
		t.Error("the element is missing")
	}
}

func TestProxyRefBeforeAndAfterMount(t *testing.T) {
	page := &proxy.Page{}
	if _, err := page.Player.Proxy(); err != oneui.ErrUnbound {
		t.Fatalf("before mount: %v", err)
	}
	h := &host{proxies: map[oneui.NodeID]*proxy.PlayerProxy{}}
	ctx := oneui.New(dom.New(), oneui.WithElementProxies(h))
	if err := ctx.Mount(page); err != nil {
		t.Fatal(err)
	}
	p, err := page.Player.Proxy()
	if err != nil || p != h.proxies[page.Player.Element().Node()] {
		t.Fatalf("proxy %v, %v", p, err)
	}
	if err := ctx.Unmount(page); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Player.Proxy(); err != oneui.ErrUnbound {
		t.Fatalf("after unmount: %v", err)
	}
	// An unmounted page no longer reacts to the element's events.
	plays := page.Plays
	p.TimeChanged.Raise("9:99")
	p.Ended.Raise(struct{}{})
	if page.Plays != plays || page.Time == "9:99" {
		t.Errorf("handlers left after unmount: plays %d, was %d; time %q", page.Plays, plays, page.Time)
	}
}

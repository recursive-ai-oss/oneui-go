//go:build oneui_reload

package proxy_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
	"recursiveai.org/go/oneui/examples/proxy"
	"recursiveai.org/go/oneui/reload"
)

type host struct {
	proxies map[oneui.NodeID]*proxy.PlayerProxy
}

func (h *host) ElementProxy(node oneui.NodeID, tag string) (any, error) {
	p, ok := h.proxies[node]
	if !ok {
		p = &proxy.PlayerProxy{}
		h.proxies[node] = p
	}
	return p, nil
}

// The interpreter that serves a reloaded template writes the typed properties, binds the reference
// and subscribes the handlers as the generated code does.
func TestReloadedTypedElement(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc, oneui.WithElementProxies(&host{proxies: map[oneui.NodeID]*proxy.PlayerProxy{}}))
	page := &proxy.Page{Source: "a.mp4", Volume: 3, Theme: proxy.Dark}
	if err := ctx.Mount(page); err != nil {
		t.Fatal(err)
	}
	if h := doc.HTML(); !strings.Contains(h, `.volume="3"`) || !strings.Contains(h, `.mode="Dark"`) || !strings.Contains(h, `.activeTab="queue"`) {
		t.Fatalf("mounted: %s", h)
	}
	p, err := page.Player.Proxy()
	if err != nil {
		t.Fatal(err)
	}
	p.TimeChanged.Raise("0:42")
	p.Ended.Raise(struct{}{})
	if n, _ := doc.Query("p"); n.TextContent() != "0:42 / 1" {
		t.Fatalf("after the events: %s", doc.HTML())
	}
	page.SetVolume(4)
	if h := doc.HTML(); !strings.Contains(h, `.volume="4"`) {
		t.Fatalf("after a state change: %s", h)
	}
	// A template that keeps the expressions and moves the element about is applied, and the handlers
	// are subscribed again.
	res, err := reload.Template(page, `<section><x-player ref="{Player}" volume="{Volume}" on:time-changed="OnTime"></x-player><p>{Time} / {Plays}</p></section>`)
	if err != nil || res.Status != reload.Applied {
		t.Fatalf("reload: %v %+v", err, res)
	}
	ctx.Commit()
	p2, err := page.Player.Proxy()
	if err != nil {
		t.Fatal(err)
	}
	p2.TimeChanged.Raise("1:00")
	// The old proxy's handlers went with the old scope.
	plays := page.Plays
	p.Ended.Raise(struct{}{})
	if page.Plays != plays {
		t.Fatalf("a handler of the replaced template still runs: %d plays, was %d", page.Plays, plays)
	}
	if n, _ := doc.Query("p"); !strings.HasPrefix(n.TextContent(), "1:00") {
		t.Fatalf("after reload: %s", doc.HTML())
	}
}

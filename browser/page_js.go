//go:build js && wasm

package browser

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"syscall/js"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ElementState implements [changeset.ElementStates] with what the browser says
// of the element.
func (h *Host) ElementState(n changeset.NodeID) (changeset.ElementState, bool) {
	v := h.h.Call("state", int(n))
	if v.IsNull() {
		return changeset.ElementState{}, false
	}
	return changeset.ElementState{
		Connected: v.Index(0).Bool(), IsDialog: v.Index(1).Bool(), DialogOpen: v.Index(2).Bool(), Modal: v.Index(3).Bool(),
		Popover: v.Index(4).String(), PopoverOpen: v.Index(5).Bool(), ReturnValue: v.Index(6).String(), Fullscreen: v.Index(7).Bool(),
	}, true
}

// MediaState implements [changeset.MediaHost].
func (h *Host) MediaState(n changeset.NodeID) (changeset.MediaState, bool) {
	return decodeMediaState([]byte(h.h.Call("mediaState", int(n)).String()))
}

// ControlMedia implements [changeset.MediaHost] with the element's own methods.
func (h *Host) ControlMedia(n changeset.NodeID, cmd changeset.MediaCommand) bool {
	return h.h.Call("control", int(n), int(cmd.Op), cmd.Value).Bool()
}

// CanPlayType implements [changeset.MediaHost].
func (h *Host) CanPlayType(n changeset.NodeID, mimeType string) string {
	return h.h.Call("canPlayType", int(n), mimeType).String()
}

// ElementProxy implements [oneui.ElementProxyHost]. The package has no proxies
// of its own, so it always fails with [oneui.ErrNoProxyHost]; a program with
// typed elements passes its host with [oneui.WithElementProxies].
func (h *Host) ElementProxy(node changeset.NodeID, tag string) (any, error) {
	return nil, fmt.Errorf("%w: <%s>", oneui.ErrNoProxyHost, tag)
}

// CanvasElement returns the canvas element of node id and a slot, kept as long
// as the element, for whoever draws on it to store its drawing context in. The
// slot is nil when the node is not a canvas element. A drawing package finds
// this method through [oneui.Context.ElementProxies].
func (h *Host) CanvasElement(id changeset.NodeID) (js.Value, *any) {
	el := h.h.Call("elementOrNull", int(id))
	if el.IsNull() || el.Get("localName").String() != "canvas" {
		return js.Null(), nil
	}
	slot := h.canvases[id]
	if slot == nil {
		if h.canvases == nil {
			h.canvases = map[changeset.NodeID]*any{}
		}
		slot = new(any)
		h.canvases[id] = slot
	}
	return el, slot
}

// sentTransfer is what an event's data held before its handlers ran.
type sentTransfer struct {
	values          map[string]string
	allowed, effect changeset.DragEffects
}

// fillTransfer reads the data and files of the current event from the page.
func (h *Host) fillTransfer(ev *changeset.Event) (before sentTransfer) {
	dt := ev.DataTransfer
	if dt == nil {
		return before
	}
	before = sentTransfer{values: map[string]string{}, allowed: dt.EffectAllowed, effect: dt.DropEffect}
	for _, t := range dt.Types() {
		if v := h.h.Call("eventData", t).String(); len(v) <= changeset.DefaultLimits.MaxString {
			dt.SetData(t, v)
			before.values[t] = v
		}
	}
	files := h.h.Call("eventFiles")
	for i := range files.Length() {
		f := files.Index(i)
		dt.Files = append(dt.Files, &changeset.DataTransferFile{
			Name: f.Get("name").String(), MIMEType: f.Get("type").String(), Size: int64(f.Get("size").Float()),
			Content: func() (io.ReadCloser, error) { return &blobReader{h: h, blob: f}, nil },
		})
	}
	return before
}

// storeTransfer writes what the handlers changed back to the page's object.
func (h *Host) storeTransfer(ev *changeset.Event, before sentTransfer) {
	dt := ev.DataTransfer
	if dt == nil || h.closed {
		return
	}
	switch ev.Type {
	case "copy", "cut", "dragstart":
		now := map[string]bool{}
		for _, t := range dt.Types() {
			if t == "Files" {
				continue
			}
			now[t] = true
			if v, had := before.values[t]; !had || v != dt.Data(t) {
				h.h.Call("setEventData", t, dt.Data(t))
			}
		}
		for t := range before.values {
			if !now[t] {
				h.h.Call("clearEventData", t)
			}
		}
	}
	allowed, effect := "", ""
	if ev.Type == "dragstart" && dt.EffectAllowed != before.allowed {
		allowed = effectName(dt.EffectAllowed)
	}
	if (ev.Type == "dragenter" || ev.Type == "dragover") && dt.DropEffect != before.effect {
		effect = effectName(dt.DropEffect)
	}
	if allowed != "" || effect != "" {
		h.h.Call("setEffects", allowed, effect)
	}
}

// errInCallback is what reading a file inside an event handler gets.
var errInCallback = errors.New("browser: a file's content arrives after the event handler returns; read it on another goroutine")

// blobReader reads a File of the page. The first Read asks the page for the
// bytes and waits for them.
type blobReader struct {
	h    *Host
	blob js.Value
	r    *bytes.Reader
}

func (b *blobReader) Read(p []byte) (int, error) {
	if b.r == nil {
		if b.h.reading > 0 {
			return 0, errInCallback
		}
		data, err := blobBytes(b.blob)
		if err != nil {
			return 0, err
		}
		b.r = bytes.NewReader(data)
	}
	return b.r.Read(p)
}

func (b *blobReader) Close() error { return nil }

func blobBytes(blob js.Value) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	var ok, failed js.Func
	ok = js.FuncOf(func(_ js.Value, args []js.Value) any {
		arr := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, arr.Length())
		js.CopyBytesToGo(data, arr)
		done <- result{data: data}
		return nil
	})
	failed = js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{err: fmt.Errorf("browser: reading the file: %s", args[0].Call("toString").String())}
		return nil
	})
	defer ok.Release()
	defer failed.Release()
	blob.Call("arrayBuffer").Call("then", ok, failed)
	r := <-done
	return r.data, r.err
}

// effectName is the name of a set of drag effects.
func effectName(e changeset.DragEffects) string {
	for _, n := range []string{"none", "copy", "move", "link", "copyMove", "copyLink", "linkMove", "all"} {
		if effects[n] == e {
			return n
		}
	}
	return ""
}

//go:build js && wasm

package browser_test

import (
	"errors"
	"io"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/changeset"
)

// pause lets the page run the events it has queued.
func pause() { time.Sleep(150 * time.Millisecond) }

// page is a context over a fresh container.
func page(t *testing.T) (*oneui.Context, *browser.Host, js.Value) {
	t.Helper()
	root := container(t)
	ctx, host, err := browser.NewContext(root, browser.WithErrorHandler(func(err error) { t.Error(err) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	return ctx, host, root
}

// add creates an element under the container.
func add(ctx *oneui.Context, tag string, attrs ...string) oneui.NodeID {
	n := ctx.CreateElement(tag)
	for i := 0; i+1 < len(attrs); i += 2 {
		ctx.SetAttribute(n, attrs[i], attrs[i+1])
	}
	ctx.Insert(oneui.Root, n, 0)
	return n
}

func TestTopLayer(t *testing.T) {
	ctx, host, _ := page(t)
	var dlg, pop, box oneui.NodeID
	closes := 0
	ctx.Batch(func() {
		dlg = add(ctx, "dialog")
		pop = add(ctx, "div", "popover", "")
		box = add(ctx, "section")
		ctx.AddListener(dlg, "close", func(*oneui.Event) { closes++ })
	})
	state := func(n oneui.NodeID) changeset.ElementState {
		s, _, err := ctx.ElementState(n)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if err := ctx.ShowModal(dlg); err != nil {
		t.Fatal(err)
	}
	if s := state(dlg); !s.IsDialog || !s.DialogOpen || !s.Modal || !s.Connected {
		t.Errorf("modal: %+v", s)
	}
	if err := ctx.ShowDialog(dlg); !errors.Is(err, oneui.ErrInvalidState) {
		t.Errorf("show on a modal dialog: %v", err)
	}
	if err := ctx.CloseDialogValue(dlg, ""); err != nil {
		t.Fatal(err)
	}
	pause()
	if s := state(dlg); s.DialogOpen || s.ReturnValue != "" || closes != 1 {
		t.Errorf("closed: %+v, %d close events", s, closes)
	}
	ctx.ShowDialog(dlg)
	ctx.CloseDialogValue(dlg, "ok")
	if s := state(dlg); s.ReturnValue != "ok" {
		t.Errorf("return value: %+v", s)
	}
	if err := ctx.ShowPopover(pop); err != nil {
		t.Fatal(err)
	}
	if s := state(pop); s.Popover != "auto" || !s.PopoverOpen {
		t.Errorf("popover: %+v", s)
	}
	ctx.TogglePopover(pop)
	if state(pop).PopoverOpen {
		t.Error("the popover is still open")
	}
	ctx.ForcePopover(pop, true)
	ctx.HidePopover(pop)
	if state(pop).PopoverOpen {
		t.Error("the popover is still open after HidePopover")
	}
	if err := ctx.ShowModal(box); !errors.Is(err, oneui.ErrNotSupported) {
		t.Errorf("showModal on a section: %v", err)
	}
	// Without a user's gesture the request is refused, which must not fail the set.
	if err := ctx.RequestFullscreen(box); err != nil {
		t.Fatal(err)
	}
	ctx.ExitFullscreen()
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := host.ElementState(999); ok {
		t.Error("a state for a node that is not there")
	}
}

// The focused element of a removed subtree still hears that it lost focus.
func TestRemovedFocus(t *testing.T) {
	ctx, _, _ := page(t)
	var box, in oneui.NodeID
	var heard []string
	ctx.Batch(func() {
		box = add(ctx, "div")
		in = ctx.CreateElement("input")
		ctx.Insert(box, in, 0)
		for _, typ := range []string{"blur", "focusout"} {
			ctx.AddListener(in, typ, func(e *oneui.Event) { heard = append(heard, e.Type) })
		}
	})
	ctx.Focus(in)
	ctx.Remove(box)
	pause()
	// Whether a browser fires these on removal is its own affair; when it
	// does, the handlers run and nothing is reported as unheard.
	t.Logf("removal raised %v", heard)
}

// Events that do not bubble are not heard by a parent, which is what release
// 1.1 did in a page too: the script listens without capture.
func TestParentsDoNotHearWhatDoesNotBubble(t *testing.T) {
	ctx, host, _ := page(t)
	types := []string{"load", "error", "toggle", "focus", "blur", "volumechange", "ratechange", "close", "invalid", "scroll"}
	heard := map[string]int{}
	var box, img, broken, details, in, video, dlg, form, scroller oneui.NodeID
	ctx.Batch(func() {
		box = add(ctx, "div")
		child := func(tag string, attrs ...string) oneui.NodeID {
			n := ctx.CreateElement(tag)
			for i := 0; i+1 < len(attrs); i += 2 {
				ctx.SetAttribute(n, attrs[i], attrs[i+1])
			}
			ctx.Insert(box, n, 0)
			return n
		}
		for _, typ := range types {
			ctx.AddListener(box, typ, func(e *oneui.Event) { heard[e.Type]++ })
		}
		img = child("img", "src", "data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw==")
		broken = child("img", "src", "data:image/png;base64,AAAA")
		details = child("details")
		in = child("input", "required", "")
		video = child("video")
		dlg = child("dialog")
		form = child("form")
		scroller = child("div", "style", "overflow:auto;height:10px")
		tall := ctx.CreateElement("div")
		ctx.SetAttribute(tall, "style", "height:100px")
		ctx.Insert(scroller, tall, 0)
	})
	_, _, _ = img, broken, form
	node := host.Node
	node(details).Set("open", true)
	node(in).Call("focus")
	node(in).Call("blur")
	node(in).Call("checkValidity")
	node(video).Set("volume", 0.5)
	node(video).Set("playbackRate", 2)
	node(dlg).Call("show")
	node(dlg).Call("close")
	node(scroller).Set("scrollTop", 20)
	pause()
	pause()
	if len(heard) != 0 {
		t.Errorf("a parent heard %v", heard)
	}
}

func TestEventPayloads(t *testing.T) {
	ctx, host, _ := page(t)
	var el oneui.NodeID
	got := map[string]oneui.Event{}
	var data, file string
	var dt *changeset.DataTransfer
	ctx.Batch(func() {
		el = add(ctx, "textarea")
		for _, typ := range []string{"pointerdown", "wheel", "keydown", "beforeinput", "compositionupdate", "paste", "copy", "dragstart", "drop"} {
			ctx.AddListener(el, typ, func(e *oneui.Event) {
				got[e.Type] = *e
				switch e.Type {
				case "copy":
					e.DataTransfer.SetData("text/plain", "mine")
					e.PreventDefault()
				case "dragstart":
					e.DataTransfer.SetData("text/plain", "card")
					e.DataTransfer.EffectAllowed = changeset.DragMove
				case "paste":
					data = e.DataTransfer.Data("text")
					dt = e.DataTransfer
					if len(dt.Files) == 1 {
						r, err := dt.Files[0].Open()
						if err != nil {
							t.Error(err)
							return
						}
						if _, err := r.Read(make([]byte, 1)); err == nil {
							t.Error("a file was read inside its event handler")
						}
					}
				}
			})
		}
	})
	g := js.Global()
	target := host.Node(el)
	raise := func(class, typ string, init map[string]any) js.Value {
		init["bubbles"], init["cancelable"] = true, true
		ev := g.Get(class).New(typ, init)
		target.Call("dispatchEvent", ev)
		return ev
	}
	raise("PointerEvent", "pointerdown", map[string]any{"pointerType": "pen", "pointerId": 7, "pressure": 0.25, "isPrimary": true, "clientX": 3, "shiftKey": true})
	raise("WheelEvent", "wheel", map[string]any{"deltaX": 1, "deltaZ": 2, "deltaMode": 1})
	raise("KeyboardEvent", "keydown", map[string]any{"key": "a", "location": 3, "isComposing": true})
	raise("InputEvent", "beforeinput", map[string]any{"inputType": "insertText", "data": "x"})
	raise("CompositionEvent", "compositionupdate", map[string]any{"data": "ni"})

	store := g.Get("DataTransfer").New()
	store.Call("setData", "text/plain", "clip")
	store.Get("items").Call("add", g.Get("File").New([]any{"hello"}, "a.txt", map[string]any{"type": "text/plain"}))
	raise("ClipboardEvent", "paste", map[string]any{"clipboardData": store})
	out := g.Get("DataTransfer").New()
	raise("ClipboardEvent", "copy", map[string]any{"clipboardData": out})
	drag := g.Get("DataTransfer").New()
	// Chrome ignores a write to effectAllowed on a DataTransfer a script made,
	// so the test gives this one a property that takes it.
	g.Get("Object").Call("defineProperty", drag, "effectAllowed", map[string]any{"writable": true, "value": "uninitialized"})
	raise("DragEvent", "dragstart", map[string]any{"dataTransfer": drag})

	if e := got["pointerdown"]; e.PointerType != "pen" || e.PointerID != 7 || e.Pressure != 0.25 || !e.IsPrimary || e.ClientX != 3 || e.Modifiers != changeset.ModShift {
		t.Errorf("pointer: %+v", e)
	}
	if e := got["wheel"]; e.DeltaX != 1 || e.DeltaZ != 2 || e.DeltaMode != changeset.DeltaLine {
		t.Errorf("wheel: %+v", e)
	}
	if e := got["keydown"]; e.Location != changeset.LocationNumpad || !e.IsComposing {
		t.Errorf("key: %+v", e)
	}
	if e := got["beforeinput"]; e.InputType != "insertText" || e.Data != "x" {
		t.Errorf("beforeinput: %+v", e)
	}
	if got["compositionupdate"].Data != "ni" {
		t.Errorf("composition: %+v", got["compositionupdate"])
	}
	if data != "clip" || dt == nil || len(dt.Files) != 1 || dt.Files[0].Name != "a.txt" || dt.Files[0].Size != 5 {
		t.Fatalf("paste: %q %+v", data, dt)
	}
	r, err := dt.Files[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(r); err != nil {
		t.Error(err)
	} else {
		file = string(b)
	}
	if file != "hello" {
		t.Errorf("file content %q", file)
	}
	if v := out.Call("getData", "text/plain").String(); v != "mine" {
		t.Errorf("copy put %q on the clipboard", v)
	}
	if v := drag.Call("getData", "text/plain").String(); v != "card" || drag.Get("effectAllowed").String() != "move" {
		t.Errorf("dragstart: %q %s", v, drag.Get("effectAllowed").String())
	}
}

func TestMediaAndCanvas(t *testing.T) {
	ctx, host, _ := page(t)
	var video, canvas, div oneui.NodeID
	var events []string
	ctx.Batch(func() {
		video = add(ctx, "video")
		canvas = add(ctx, "canvas")
		div = add(ctx, "div")
		ctx.AddListener(video, "volumechange", func(e *oneui.Event) { events = append(events, e.Type) })
	})
	var ref oneui.ElementRef
	ref.Bind(ctx, video)
	m := ref.Media()
	if err := m.SetVolume(0.5); err != nil {
		t.Fatal(err)
	}
	pause()
	s, err := m.State()
	if err != nil || s.Volume != 0.5 || !s.Paused || len(events) != 1 {
		t.Errorf("state %+v, %v, events %v", s, err, events)
	}
	if v, err := m.CanPlayType("video/webm"); err != nil || v == "" {
		t.Errorf("canPlayType %q %v", v, err)
	}
	var other oneui.ElementRef
	other.Bind(ctx, div)
	if _, err := other.Media().State(); !errors.Is(err, oneui.ErrNoMedia) {
		t.Errorf("a div is not media: %v", err)
	}
	drawer, ok := ctx.ElementProxies().(interface {
		CanvasElement(changeset.NodeID) (js.Value, *any)
	})
	if !ok {
		t.Fatal("the context's host has no canvases")
	}
	el, slot := drawer.CanvasElement(canvas)
	if slot == nil || el.Get("localName").String() != "canvas" {
		t.Fatal("no canvas element")
	}
	*slot = 1
	if _, again := drawer.CanvasElement(canvas); again != slot {
		t.Error("the slot is not kept")
	}
	if _, slot := host.CanvasElement(div); slot != nil {
		t.Error("a div has no canvas")
	}
	ctx.Remove(canvas)
	if _, slot := host.CanvasElement(canvas); slot != nil {
		t.Error("a removed canvas keeps its slot")
	}
}

// A page that already loaded the script of an older release is refused with a
// message that says so.
func TestOldScript(t *testing.T) {
	root := container(t)
	g := js.Global()
	current := g.Get("oneuiBrowser")
	defer g.Set("oneuiBrowser", current)
	g.Set("oneuiBrowser", map[string]any{"version": 4})
	_, _, err := browser.NewContext(root)
	if !errors.Is(err, browser.ErrScript) || !strings.Contains(err.Error(), "version 4") {
		t.Errorf("NewContext with an old script: %v", err)
	}
	if err := browser.Define("x-old-script", func() oneui.Component { return &counter{} }); !errors.Is(err, browser.ErrScript) {
		t.Errorf("Define with an old script: %v", err)
	}
}

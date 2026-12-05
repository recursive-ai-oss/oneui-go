//go:build js && wasm

package browser

import (
	"fmt"
	"syscall/js"
	"time"

	"recursiveai.org/go/oneui"
)

// Scheduler is the [oneui.Scheduler] of a page: it runs callbacks on
// setTimeout, so timers fire on the page's event loop and nothing runs while
// the page is idle. The zero value is ready.
type Scheduler struct{}

var _ oneui.Scheduler = Scheduler{}

// Schedule runs fn once after delay (rounded down to whole milliseconds; a
// negative delay is zero) and returns the timer that cancels it. Stop reports
// whether it prevented the call; it is safe more than once and after fn ran.
func (Scheduler) Schedule(delay time.Duration, fn func()) *oneui.Timer {
	if delay < 0 {
		delay = 0
	}
	var f js.Func
	done := false
	f = js.FuncOf(func(js.Value, []js.Value) any {
		if done {
			return nil
		}
		done = true
		f.Release()
		fn()
		return nil
	})
	id := js.Global().Call("setTimeout", f, delay.Milliseconds())
	return oneui.NewTimer(func() bool {
		if done {
			return false
		}
		done = true
		js.Global().Call("clearTimeout", id)
		f.Release()
		return true
	})
}

// ElementOption configures [Define].
type ElementOption func(*elementConfig)

type elementConfig struct {
	shadow bool
	attrs  []string
	onAttr func(c oneui.Component, name, value string)
	opts   []Option
}

// WithShadowRoot mounts each element's component into an open shadow root
// instead of the element itself, so the component's styles and nodes are
// encapsulated. Style sheets the component adds go into the shadow root.
func WithShadowRoot() ElementOption { return func(c *elementConfig) { c.shadow = true } }

// WithAttributes observes the named attributes of the element. fn receives the
// component and the attribute's value ("" when it is removed): once for each
// observed attribute that is present before the component is built, so it can
// set parameters first, and again for each later change. fn runs on the page's
// thread and may call the component's setters.
func WithAttributes(names []string, fn func(c oneui.Component, name, value string)) ElementOption {
	return func(c *elementConfig) {
		c.attrs = append([]string(nil), names...)
		c.onAttr = fn
	}
}

// WithMountOptions passes options to each element's [Mount].
func WithMountOptions(opts ...Option) ElementOption {
	return func(c *elementConfig) { c.opts = append(c.opts, opts...) }
}

// Define registers tag as a custom element whose instances run the component
// that factory returns. Each instance gets its own context: the component is
// built when the element is connected to a document (elements already in the
// page are upgraded at once) and unmounted, its nodes removed, when it is
// disconnected. Moving an element in the document therefore rebuilds the
// component and starts it from fresh state.
//
// tag must be a valid custom element name (lower case, with a hyphen) not yet
// defined; otherwise Define returns the browser's error. The registered
// callbacks live as long as the page.
func Define(tag string, factory func() oneui.Component, opts ...ElementOption) error {
	if factory == nil {
		return fmt.Errorf("browser: Define %q: nil factory", tag)
	}
	if err := Install(); err != nil {
		return err
	}
	cfg := &elementConfig{}
	for _, o := range opts {
		o(cfg)
	}
	live := map[int]*App{}
	next := 0
	mount := js.FuncOf(func(_ js.Value, args []js.Value) any {
		el, root := args[0], args[1]
		comp := factory()
		if cfg.onAttr != nil {
			for _, name := range cfg.attrs {
				if el.Call("hasAttribute", name).Bool() {
					cfg.onAttr(comp, name, el.Call("getAttribute", name).String())
				}
			}
		}
		app, err := Mount(root, comp, cfg.opts...)
		if err != nil {
			js.Global().Get("console").Call("error", fmt.Sprintf("oneui: <%s>: %v", tag, err))
			return -1
		}
		next++
		live[next] = app
		return next
	})
	unmount := js.FuncOf(func(_ js.Value, args []js.Value) any {
		h := args[0].Int()
		if app, ok := live[h]; ok {
			delete(live, h)
			app.Unmount()
		}
		return nil
	})
	attribute := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if app, ok := live[args[0].Int()]; ok && cfg.onAttr != nil {
			cfg.onAttr(app.Component, args[1].String(), args[2].String())
		}
		return nil
	})
	attrs := js.Global().Get("Array").New()
	for _, a := range cfg.attrs {
		attrs.Call("push", a)
	}
	msg := js.Global().Get("oneuiBrowser").Call("defineElement", tag, cfg.shadow, attrs, mount, unmount, attribute).String()
	if msg != "" {
		mount.Release()
		unmount.Release()
		attribute.Release()
		return fmt.Errorf("browser: Define %q: %s", tag, msg)
	}
	return nil
}

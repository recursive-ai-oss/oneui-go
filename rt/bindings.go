package rt

import (
	"fmt"
	"strconv"

	"recursiveai.org/go/oneui"
)

// Each function below creates what it binds, writes the first value and
// registers a binding that writes again only when the value differs from the
// last one written.

type textBind struct {
	ctx  *oneui.Context
	n    oneui.NodeID
	last string
	f    func() string
}

func (b *textBind) run() {
	if v := b.f(); v != b.last {
		b.last = v
		b.ctx.SetText(b.n, v)
	}
}

// Text creates a text node bound to f.
func Text(s *Scope, mask uint64, always bool, f func() string) oneui.NodeID {
	b := &textBind{ctx: s.Ctx, f: f, last: f()}
	b.n = s.Ctx.CreateText(b.last)
	s.addRunner(mask, always, b)
	return b.n
}

type attrBind struct {
	ctx  *oneui.Context
	n    oneui.NodeID
	name string
	last string
	f    func() string
}

func (b *attrBind) run() {
	if v := b.f(); v != b.last {
		b.last = v
		b.ctx.SetAttribute(b.n, b.name, v)
	}
}

// Attr binds attribute name of n to f; the attribute is always present.
func Attr(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() string) {
	b := &attrBind{ctx: s.Ctx, n: n, name: name, f: f, last: f()}
	b.ctx.SetAttribute(n, name, b.last)
	s.addRunner(mask, always, b)
}

// AttrOpt binds attribute name of n to f; an empty value removes the attribute.
func AttrOpt(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() string) {
	last := f()
	ctx := s.Ctx
	if last != "" {
		ctx.SetAttribute(n, name, last)
	}
	s.add(mask, always, func() {
		v := f()
		if v == last {
			return
		}
		last = v
		if v == "" {
			ctx.RemoveAttribute(n, name)
		} else {
			ctx.SetAttribute(n, name, v)
		}
	})
}

// BoolAttr binds the presence of attribute name of n to f.
func BoolAttr(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() bool) {
	last := f()
	ctx := s.Ctx
	if last {
		ctx.SetAttribute(n, name, "")
	}
	s.add(mask, always, func() {
		v := f()
		if v == last {
			return
		}
		last = v
		if v {
			ctx.SetAttribute(n, name, "")
		} else {
			ctx.RemoveAttribute(n, name)
		}
	})
}

type classBind struct {
	ctx  *oneui.Context
	n    oneui.NodeID
	name string
	last bool
	f    func() bool
}

func (b *classBind) run() {
	if v := b.f(); v != b.last {
		b.last = v
		b.ctx.SetClass(b.n, b.name, v)
	}
}

// Class binds whether n has class name to f.
func Class(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() bool) {
	b := &classBind{ctx: s.Ctx, n: n, name: name, f: f, last: f()}
	if b.last {
		b.ctx.SetClass(n, name, true)
	}
	s.addRunner(mask, always, b)
}

// Style binds inline style property prop of n to f; an empty value removes it.
func Style(s *Scope, n oneui.NodeID, prop string, mask uint64, always bool, f func() string) {
	last := f()
	ctx := s.Ctx
	if last != "" {
		ctx.SetStyle(n, prop, last)
	}
	s.add(mask, always, func() {
		v := f()
		if v == last {
			return
		}
		last = v
		if v == "" {
			ctx.RemoveStyle(n, prop)
		} else {
			ctx.SetStyle(n, prop, v)
		}
	})
}

// Prop binds DOM property name ("value", "checked") of n to f.
func Prop(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() string) {
	prop(s, n, name, mask, always, f)
}

// prop is Prop returning the last value written, which a two-way binding sets to the value the
// user typed so the control is not written back what it already shows.
func prop(s *Scope, n oneui.NodeID, name string, mask uint64, always bool, f func() string) *string {
	last := f()
	ctx := s.Ctx
	ctx.SetProperty(n, name, last)
	s.add(mask, always, func() {
		if v := f(); v != last {
			last = v
			ctx.SetProperty(n, name, v)
		}
	})
	return &last
}

// BindValue is bind:value: it keeps the value property of n equal to get()
// and calls set with the control's value on each event of type event.
func BindValue(s *Scope, n oneui.NodeID, event string, mask uint64, always bool, get func() string, set func(string)) {
	last := prop(s, n, "value", mask, always, get)
	l := s.Ctx.AddListener(n, event, func(e *oneui.Event) {
		*last = e.Value
		set(e.Value)
	})
	s.cleanups = append(s.cleanups, l.Remove)
}

// BindChecked is bind:checked for checkbox and radio inputs.
func BindChecked(s *Scope, n oneui.NodeID, mask uint64, always bool, get func() bool, set func(bool)) {
	last := prop(s, n, "checked", mask, always, func() string { return strconv.FormatBool(get()) })
	l := s.Ctx.AddListener(n, "change", func(e *oneui.Event) {
		*last = strconv.FormatBool(e.Checked)
		set(e.Checked)
	})
	s.cleanups = append(s.cleanups, l.Remove)
}

// ListenValue stands in for [BindValue] when a caller of a forward-attrs
// element writes its value: the component still hears the input and writes
// nothing.
func ListenValue(s *Scope, n oneui.NodeID, event string, _ uint64, _ bool, _ func() string, set func(string)) {
	Listen(s, n, event, func(e *oneui.Event) { set(e.Value) })
}

// ListenChecked is [ListenValue] for [BindChecked].
func ListenChecked(s *Scope, n oneui.NodeID, _ uint64, _ bool, _ func() bool, set func(bool)) {
	Listen(s, n, "change", func(e *oneui.Event) { set(e.Checked) })
}

// Listen adds a handler for DOM events of type typ on n.
func Listen(s *Scope, n oneui.NodeID, typ string, h func(*oneui.Event)) {
	if typ == "blur" || typ == "focusout" {
		// The focused element of a removed subtree hears these after its
		// component is gone; a component that is no longer mounted does not.
		owner, inner := s.Owner, h
		h = func(e *oneui.Event) {
			if owner.IsMounted() {
				inner(e)
			}
		}
	}
	l := s.Ctx.AddListener(n, typ, h)
	// A node that outlives its scope (template reload keeps unchanged elements) must not keep the
	// old handler.
	s.cleanups = append(s.cleanups, l.Remove)
}

// Ref binds an element reference to n.
func Ref(s *Scope, r *oneui.ElementRef, n oneui.NodeID) { r.Bind(s.Ctx, n) }

// Format renders a template value as text with no locale: nil is empty, a
// bool is "true" or "false", integers are decimal, floats use the shortest
// representation that round-trips, a fmt.Stringer or error uses its method,
// anything else uses fmt.Sprint. Generated code uses it for {expr} text.
func Format(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int8, int16, int32, int64:
		return strconv.FormatInt(toInt64(x), 10)
	case uint, uint8, uint16, uint32, uint64:
		return strconv.FormatUint(toUint64(x), 10)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case fmt.Stringer:
		return x.String()
	case error:
		return x.Error()
	}
	return fmt.Sprint(v)
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	}
	return v.(int64)
}

func toUint64(v any) uint64 {
	switch x := v.(type) {
	case uint:
		return uint64(x)
	case uint8:
		return uint64(x)
	case uint16:
		return uint64(x)
	case uint32:
		return uint64(x)
	}
	return v.(uint64)
}

// ParseInt parses the text of a two-way binding whose target is a signed
// integer type other than int; ok is false for text that is not a number the type holds.
func ParseInt[T ~int | ~int8 | ~int16 | ~int32 | ~int64](v string) (T, bool) {
	x, err := strconv.Atoi(v)
	y := T(x)
	return y, err == nil && int(y) == x
}

// ParseUint is [ParseInt] for the unsigned types.
func ParseUint[T ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr](v string) (T, bool) {
	x, err := strconv.ParseUint(v, 10, 64)
	y := T(x)
	return y, err == nil && uint64(y) == x
}

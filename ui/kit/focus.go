package kit

import (
	"fmt"

	"recursiveai.org/go/oneui/ui"
)

// FocusHelpers: small tools for screens that manage focus.

// AsDefaultFocus marks e as the element [FocusDefault] focuses first.
func AsDefaultFocus(e *ui.Element) { e.Class(DefaultFocusClass) }

// FocusDefault focuses the element under screen marked with
// [AsDefaultFocus], else its first focusable element, and returns it (nil
// when nothing can take focus).
func FocusDefault(t *ui.Tree, screen *ui.Element) *ui.Element {
	t.Update()
	var first, marked *ui.Element
	var walk func(*ui.Element)
	walk = func(e *ui.Element) {
		if marked != nil || !e.EffectivelyVisible() {
			return
		}
		if e.IsFocusable() && e.EffectivelyEnabled() {
			if first == nil {
				first = e
			}
			if e.HasClass(DefaultFocusClass) {
				marked = e
				return
			}
		}
		for _, c := range e.Children() {
			walk(c)
		}
	}
	walk(screen)
	target := marked
	if target == nil {
		target = first
	}
	if target != nil && t.Focus(target) {
		return target
	}
	return nil
}

// FocusGroup makes the arrow keys along one axis (Left and Right when
// horizontal, Up and Down otherwise) move focus between the focusable
// elements under e in document order. With wrap the ends connect; without,
// an arrow at an end is left unhandled so the normal navigation can leave the group.
func FocusGroup(e *ui.Element, horizontal, wrap bool) {
	prev, next := "ArrowUp", "ArrowDown"
	if horizontal {
		prev, next = "ArrowLeft", "ArrowRight"
	}
	e.On(ui.KeyDown, func(_ *ui.Element, ev *ui.Event) bool {
		if ev.Key != prev && ev.Key != next {
			return false
		}
		t := e.Tree()
		if t == nil || t.Focused() == nil {
			return false
		}
		var items []*ui.Element
		var walk func(*ui.Element)
		walk = func(x *ui.Element) {
			if !x.EffectivelyVisible() {
				return
			}
			if x.IsFocusable() && x.EffectivelyEnabled() {
				items = append(items, x)
			}
			for _, c := range x.Children() {
				walk(c)
			}
		}
		walk(e)
		cur := -1
		for i, x := range items {
			if x == t.Focused() {
				cur = i
			}
		}
		if cur < 0 {
			return false
		}
		j := cur + 1
		if ev.Key == prev {
			j = cur - 1
		}
		if j < 0 || j >= len(items) {
			if !wrap {
				return false
			}
			j = (j + len(items)) % len(items)
		}
		return t.Focus(items[j])
	})
}

var _ = fmt.Sprint

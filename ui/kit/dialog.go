package kit

import (
	"fmt"

	"recursiveai.org/go/oneui/ui"
)

// DialogView is a modal dialog: hidden until [DialogView.Open], it covers the
// screen with an overlay, traps focus in its panel, and on closing returns
// focus to what had it before. Escape closes it and calls the cancel callback.
type DialogView struct {
	root, panel, buttons *ui.Element
	id                   string
	open                 bool
	opener               *ui.Element
	onCancel             func()
	defaultBtn           *ui.Element
	n                    int
	bindOpen             func() bool
}

// Dialog returns a dialog with a title and a body (kind "Dialog"). Add
// buttons with [DialogView.AddButton], which appear in the row
// "<id>/buttons". Options read: [ID] and [OnCancel], whose function (which may
// be nil) runs when Escape closes the dialog.
func Dialog(title string, body *ui.Element, opt ...Option) *DialogView {
	o := newOptions(opt)
	id, onCancel := o.id, o.onCancel
	d := &DialogView{id: id, onCancel: onCancel}
	d.root = ui.NewElement("Dialog").SetRole("dialog").SetVisible(false)
	if id != "" {
		d.root.Named(id)
	}
	d.root.Style(func(s *ui.Style) {
		s.Position(ui.PositionFixed).Inset(ui.Px(0)).Direction(ui.DirectionColumn).AlignItems(ui.AlignCenter).JustifyContent(ui.AlignCenter)
		s.Var("background-color", "--kit-overlay", ui.StyleValue{})
	})
	d.panel = ui.NewElement("Panel").Class("panel").Column().TrapFocus(true)
	d.panel.Style(func(s *ui.Style) { s.Gap(ui.Px(12)) })
	d.buttons = ui.NewElement("Box").Named(id + "/buttons").Row()
	d.buttons.Style(func(s *ui.Style) { s.Gap(ui.Px(8)).JustifyContent(ui.AlignEnd) })
	_ = d.panel.Add(ui.Label(title).Class("title"))
	if body != nil {
		_ = d.panel.Add(body)
	}
	_ = d.panel.Add(d.buttons)
	_ = d.root.Add(d.panel)
	d.root.OnCancel(func() {
		if d.open {
			d.Close()
			if d.onCancel != nil {
				d.onCancel()
			}
		}
	})
	d.root.OnUpdate(func(*ui.Element) {
		if d.bindOpen != nil {
			if want := d.bindOpen(); want != d.open {
				if want {
					d.Open()
				} else {
					d.Close()
				}
			}
		}
	})
	return d
}

// AddButton appends a button. Clicking it closes the dialog and then calls
// onClick (which may be nil). The button with isDefault set takes focus when
// the dialog opens. The element's id is bid, or "<id>/buttons/<i>" when empty.
func (d *DialogView) AddButton(text string, onClick func(), kind ButtonKind, isDefault bool, bid string) *ui.Element {
	if bid == "" {
		bid = fmt.Sprintf("%s/buttons/%d", d.id, d.n)
	}
	d.n++
	b := Button(text, func() {
		d.Close()
		if onClick != nil {
			onClick()
		}
	}, ID(bid), Kind(kind))
	if isDefault {
		d.defaultBtn = b
	}
	_ = d.buttons.Add(b)
	return b
}

// BindOpen makes the dialog follow f on every Update: it opens when f turns
// true and closes when it turns false.
func (d *DialogView) BindOpen(f func() bool) { d.bindOpen = f }

// Element returns the dialog's root element, to add to a screen.
func (d *DialogView) Element() *ui.Element { return d.root }

// Buttons returns the element holding the buttons.
func (d *DialogView) Buttons() *ui.Element { return d.buttons }

// IsOpen reports whether the dialog is showing.
func (d *DialogView) IsOpen() bool { return d.open }

// Open shows the dialog and focuses its default button, else its first
// focusable element. Opening an open dialog does nothing.
func (d *DialogView) Open() {
	if d.open {
		return
	}
	d.open = true
	t := d.root.Tree()
	if t != nil {
		d.opener = t.Focused()
	}
	d.root.SetVisible(true)
	if t == nil {
		return
	}
	target := d.defaultBtn
	if target == nil {
		target = firstFocusable(d.panel)
	}
	if target != nil {
		t.Focus(target)
	}
}

// Close hides the dialog and returns focus to the element that had it when
// the dialog opened. Closing a closed dialog does nothing.
func (d *DialogView) Close() {
	if !d.open {
		return
	}
	d.open = false
	d.root.SetVisible(false)
	if t := d.root.Tree(); t != nil {
		if d.opener != nil {
			t.Focus(d.opener)
		} else {
			t.Focus(nil)
		}
	}
	d.opener = nil
}

func firstFocusable(e *ui.Element) *ui.Element {
	if e.IsFocusable() {
		return e
	}
	for _, c := range e.Children() {
		if f := firstFocusable(c); f != nil {
			return f
		}
	}
	return nil
}

// ConfirmDialog returns a dialog with a message and a cancel and a confirm
// button ("<id>/buttons/0" and "<id>/buttons/1"). Confirming calls
// onConfirm (which may be nil); cancelling (the button or Escape) calls the
// [OnCancel] function. Options read: [ID], [OnCancel], [ConfirmText] ("OK"
// by default), [CancelText] ("Cancel") and [Danger], which styles the confirm
// button as dangerous and makes the cancel button take focus first.
func ConfirmDialog(title, message string, onConfirm func(), opt ...Option) *DialogView {
	o := newOptions(opt)
	confirmText, cancelText := "OK", "Cancel"
	if o.hasConfirmTx {
		confirmText = o.confirmText
	}
	if o.hasCancelTx {
		cancelText = o.cancelText
	}
	danger, onCancel := o.danger, o.onCancel
	d := Dialog(title, ui.Label(message), opt...)
	d.AddButton(cancelText, onCancel, ButtonNormal, danger, "")
	kind := ButtonPrimary
	if danger {
		kind = ButtonDanger
	}
	d.AddButton(confirmText, onConfirm, kind, !danger, "")
	return d
}

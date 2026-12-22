package oneui

import (
	"fmt"

	"recursiveai.org/go/oneui/changeset"
)

// The errors HTML gives the dialog and popover methods. Test with errors.Is;
// each wraps [ErrInvalidOperation].
var (
	// ErrNotSupported is a dialog method on an element that is not a dialog,
	// or a popover method on one without the popover attribute (DOMException
	// NotSupportedError).
	ErrNotSupported = fmt.Errorf("%w: NotSupportedError", ErrInvalidOperation)
	// ErrInvalidState is a method the element's state does not allow, such
	// as showModal on a dialog that is open but not modal (DOMException
	// InvalidStateError).
	ErrInvalidState = fmt.Errorf("%w: InvalidStateError", ErrInvalidOperation)
)

// ElementState reports the dialog, popover and fullscreen state of an element,
// committing first like every query. ok is false for a node the document does
// not know. It fails with [ErrNoQueries] when the document does not track this
// state.
func (c *Context) ElementState(n NodeID) (s changeset.ElementState, ok bool, err error) {
	if _, tracked := c.queries.(changeset.ElementStates); !tracked || c.noQueries {
		return s, false, ErrNoQueries
	}
	if _, err := c.ask(); err != nil {
		return s, false, err
	}
	s, ok = c.queries.(changeset.ElementStates).ElementState(n)
	return s, ok, nil
}

// topLayer records a dialog, popover or fullscreen command for n. check looks
// at the element's state and says whether the command would change anything, or
// why HTML forbids it; a document that tracks no state gets every command.
func (c *Context) topLayer(n NodeID, ch changeset.Change, check func(changeset.ElementState) (bool, error)) error {
	if !c.nodes.alive(n) {
		return ErrUnbound
	}
	s, ok, err := c.ElementState(n)
	switch {
	case err != nil && err != ErrNoQueries:
		return err
	case ok:
		if do, err := check(s); err != nil || !do {
			return err
		}
	}
	ch.Node = n
	c.Batch(func() { c.record(ch) })
	return nil
}

func needDialog(s changeset.ElementState, method string) error {
	if !s.IsDialog {
		return fmt.Errorf("%w: %s needs a dialog element", ErrNotSupported, method)
	}
	return nil
}

func needPopover(s changeset.ElementState, method string) error {
	if s.Popover == "" {
		return fmt.Errorf("%w: %s needs an element with the popover attribute", ErrNotSupported, method)
	}
	return nil
}

// ShowModal is dialog.showModal(). It does nothing on a dialog that is already
// modal.
func (c *Context) ShowModal(n NodeID) error {
	return c.topLayer(n, changeset.NewShowModal(0), func(s changeset.ElementState) (bool, error) {
		if err := needDialog(s, "ShowModal"); err != nil {
			return false, err
		}
		switch {
		case s.DialogOpen && s.Modal:
			return false, nil
		case s.DialogOpen:
			return false, fmt.Errorf("%w: the dialog is open and not modal", ErrInvalidState)
		case !s.Connected:
			return false, fmt.Errorf("%w: the dialog is not in the document", ErrInvalidState)
		case s.PopoverOpen:
			return false, fmt.Errorf("%w: the dialog is a showing popover", ErrInvalidState)
		}
		return true, nil
	})
}

// ShowDialog is dialog.show(). It does nothing on a dialog that is already open
// and not modal.
func (c *Context) ShowDialog(n NodeID) error {
	return c.topLayer(n, changeset.NewShowDialog(0), func(s changeset.ElementState) (bool, error) {
		if err := needDialog(s, "Show"); err != nil {
			return false, err
		}
		switch {
		case s.DialogOpen && s.Modal:
			return false, fmt.Errorf("%w: the dialog is modal", ErrInvalidState)
		case s.DialogOpen:
			return false, nil
		case s.PopoverOpen:
			return false, fmt.Errorf("%w: the dialog is a showing popover", ErrInvalidState)
		}
		return true, nil
	})
}

// CloseDialog is dialog.close(); a returnValue, if one is given, becomes the
// dialog's. It does nothing on a closed dialog.
func (c *Context) CloseDialog(n NodeID, returnValue ...string) error {
	ch := changeset.NewCloseDialog(0)
	if len(returnValue) > 0 {
		ch = changeset.NewCloseDialogValue(0, returnValue[0])
	}
	return c.topLayer(n, ch, func(s changeset.ElementState) (bool, error) {
		return s.DialogOpen, needDialog(s, "Close")
	})
}

func mayShowPopover(s changeset.ElementState) (bool, error) {
	switch {
	case !s.Connected:
		return false, fmt.Errorf("%w: the popover is not in the document", ErrInvalidState)
	case s.IsDialog && s.DialogOpen:
		return false, fmt.Errorf("%w: the popover is an open dialog", ErrInvalidState)
	case s.Fullscreen:
		return false, fmt.Errorf("%w: the popover is the fullscreen element", ErrInvalidState)
	}
	return true, nil
}

// ShowPopover is element.showPopover(). It does nothing on a showing popover.
func (c *Context) ShowPopover(n NodeID) error {
	return c.topLayer(n, changeset.NewShowPopover(0), func(s changeset.ElementState) (bool, error) {
		if err := needPopover(s, "ShowPopover"); err != nil || s.PopoverOpen {
			return false, err
		}
		return mayShowPopover(s)
	})
}

// HidePopover is element.hidePopover(). It does nothing on a hidden popover.
func (c *Context) HidePopover(n NodeID) error {
	return c.topLayer(n, changeset.NewHidePopover(0), func(s changeset.ElementState) (bool, error) {
		return s.PopoverOpen, needPopover(s, "HidePopover")
	})
}

// TogglePopover is element.togglePopover(force): with force it only shows the
// popover (true) or only hides it (false).
func (c *Context) TogglePopover(n NodeID, force ...bool) error {
	ch := changeset.NewTogglePopover(0)
	if len(force) > 0 {
		ch = changeset.NewForcePopover(0, force[0])
	}
	return c.topLayer(n, ch, func(s changeset.ElementState) (bool, error) {
		if err := needPopover(s, "TogglePopover"); err != nil {
			return false, err
		}
		open := !s.PopoverOpen
		if len(force) > 0 {
			open = force[0]
		}
		switch {
		case open == s.PopoverOpen:
			return false, nil
		case open:
			return mayShowPopover(s)
		}
		return true, nil
	})
}

// RequestFullscreen is element.requestFullscreen(). The outcome is the
// element's fullscreenchange or fullscreenerror event.
func (c *Context) RequestFullscreen(n NodeID) error {
	return c.topLayer(n, changeset.NewRequestFullscreen(0), func(s changeset.ElementState) (bool, error) {
		return !s.Fullscreen, nil
	})
}

// ExitFullscreen is document.exitFullscreen().
func (c *Context) ExitFullscreen() {
	c.Batch(func() { c.record(changeset.NewExitFullscreen()) })
}

// ShowModal shows the dialog as modal; see [Context.ShowModal].
func (r *ElementRef) ShowModal() error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.ShowModal(r.node)
}

// Show is dialog.show(); see [Context.ShowDialog].
func (r *ElementRef) Show() error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.ShowDialog(r.node)
}

// Close closes the dialog; see [Context.CloseDialog].
func (r *ElementRef) Close(returnValue ...string) error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.CloseDialog(r.node, returnValue...)
}

// ShowPopover shows the element as a popover; see [Context.ShowPopover].
func (r *ElementRef) ShowPopover() error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.ShowPopover(r.node)
}

// HidePopover hides the popover; see [Context.HidePopover].
func (r *ElementRef) HidePopover() error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.HidePopover(r.node)
}

// TogglePopover toggles the popover; see [Context.TogglePopover].
func (r *ElementRef) TogglePopover(force ...bool) error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.TogglePopover(r.node, force...)
}

// RequestFullscreen shows the element on the whole screen; see
// [Context.RequestFullscreen].
func (r *ElementRef) RequestFullscreen() error {
	if err := r.check(); err != nil {
		return err
	}
	return r.ctx.RequestFullscreen(r.node)
}

// ExitFullscreen is document.exitFullscreen().
func (r *ElementRef) ExitFullscreen() error {
	if err := r.check(); err != nil {
		return err
	}
	r.ctx.ExitFullscreen()
	return nil
}

// State reports the element's dialog, popover and fullscreen state; see
// [Context.ElementState].
func (r *ElementRef) State() (changeset.ElementState, error) {
	if err := r.check(); err != nil {
		return changeset.ElementState{}, err
	}
	s, _, err := r.ctx.ElementState(r.node)
	return s, err
}

// IsDialogOpen reports whether the element is an open dialog.
func (r *ElementRef) IsDialogOpen() (bool, error) {
	s, err := r.State()
	return s.DialogOpen, err
}

// IsPopoverOpen reports whether the element is a showing popover.
func (r *ElementRef) IsPopoverOpen() (bool, error) {
	s, err := r.State()
	return s.PopoverOpen, err
}

// ReturnValue is the dialog's returnValue.
func (r *ElementRef) ReturnValue() (string, error) {
	s, err := r.State()
	return s.ReturnValue, err
}

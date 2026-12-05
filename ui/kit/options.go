package kit

// Option is an optional setting of a widget constructor. Each constructor
// takes its required arguments positionally and the rest as options; an
// option a constructor has no use for is ignored. The constructor's doc says
// which it reads.
type Option func(*options)

type options struct {
	id           string
	kind         ButtonKind
	placeholder  string
	horizontal   bool
	showValue    bool
	danger       bool
	confirmText  string
	cancelText   string
	onCancel     func()
	hasConfirmTx bool
	hasCancelTx  bool
}

func newOptions(opt []Option) options {
	var o options
	for _, f := range opt {
		if f != nil {
			f(&o)
		}
	}
	return o
}

// ID names the widget's root element (ui.Element.Named); the parts of a
// widget are named "<id>/<part>". The default is no name.
func ID(id string) Option { return func(o *options) { o.id = id } }

// Kind sets a button's look; the default is [ButtonNormal]. Read by Button,
// ButtonFunc and ToggleButton.
func Kind(k ButtonKind) Option { return func(o *options) { o.kind = k } }

// Placeholder sets the muted text shown while a text field is empty or a
// dropdown has no choice. Read by TextField and Dropdown.
func Placeholder(text string) Option { return func(o *options) { o.placeholder = text } }

// Horizontal lays a radio group or a scroll view out along the x axis (a
// scroll view scrolls horizontally too). Read by RadioGroup and NewScrollView.
func Horizontal() Option { return func(o *options) { o.horizontal = true } }

// ShowValue makes a slider show its current value beside the track. Read by
// Slider.
func ShowValue() Option { return func(o *options) { o.showValue = true } }

// Danger gives a confirm dialog's confirm button the destructive look. Read by
// ConfirmDialog.
func Danger() Option { return func(o *options) { o.danger = true } }

// ConfirmText sets the label of a confirm dialog's confirm button; the
// default is "OK". Read by ConfirmDialog.
func ConfirmText(text string) Option {
	return func(o *options) { o.confirmText, o.hasConfirmTx = text, true }
}

// CancelText sets the label of a confirm dialog's cancel button; the default
// is "Cancel". Read by ConfirmDialog.
func CancelText(text string) Option {
	return func(o *options) { o.cancelText, o.hasCancelTx = text, true }
}

// OnCancel sets the function that runs when a dialog is dismissed (Escape or
// its cancel button); it may be nil. Read by Dialog and ConfirmDialog.
func OnCancel(f func()) Option { return func(o *options) { o.onCancel = f } }

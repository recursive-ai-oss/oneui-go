package kit

import (
	"recursiveai.org/go/oneui/ui"
)

// Tokens are the colours and lengths a theme defines. [Theme] publishes
// them as the custom properties --kit-bg, --kit-panel, --kit-raised,
// --kit-field, --kit-hover, --kit-active, --kit-select, --kit-border,
// --kit-text, --kit-muted, --kit-accent, --kit-accent-text, --kit-danger,
// --kit-danger-text, --kit-focus, --kit-ok, --kit-overlay, --kit-shadow,
// --kit-radius, --kit-focus-width and --kit-font-size at the root, where
// any rule can read them with Style.Var.
type Tokens struct {
	Background, Panel, Raised, Field, Hover, Active, Selection ui.Color
	Border, Text, TextMuted, Accent, AccentText                ui.Color
	Danger, DangerText, Focus, Success, Overlay, Shadow        ui.Color
	Radius, FocusWidth, FontSize                               ui.Length
}

func hex(s string) ui.Color {
	c, err := ui.Hex(s)
	if err != nil {
		panic(err) // a constant of this package
	}
	return c
}

// Light returns the light theme's tokens.
func Light() Tokens {
	return Tokens{
		Background: hex("#ffffff"), Panel: hex("#f8f8f9"), Raised: hex("#ffffff"), Field: hex("#ffffff"), Hover: hex("#f1f1f3"),
		Active: hex("#e4e4e7"), Selection: hex("#dbe7ff"), Border: hex("#d4d4d8"), Text: hex("#0a0a0a"), TextMuted: hex("#52525b"),
		Accent: hex("#18181b"), AccentText: hex("#fafafa"), Danger: hex("#b91c1c"), DangerText: hex("#ffffff"), Focus: hex("#2563eb"),
		Success: hex("#15803d"), Overlay: hex("#00000080"), Shadow: hex("#00000040"),
		Radius: ui.Px(6), FocusWidth: ui.Px(2), FontSize: ui.Px(14),
	}
}

// Dark returns the dark theme's tokens.
func Dark() Tokens {
	return Tokens{
		Background: hex("#0a0a0a"), Panel: hex("#18181b"), Raised: hex("#1f1f23"), Field: hex("#1f1f23"), Hover: hex("#27272a"),
		Active: hex("#3f3f46"), Selection: hex("#1e3a8a"), Border: hex("#3f3f46"), Text: hex("#fafafa"), TextMuted: hex("#a1a1aa"),
		Accent: hex("#fafafa"), AccentText: hex("#18181b"), Danger: hex("#dc2626"), DangerText: hex("#ffffff"), Focus: hex("#60a5fa"),
		Success: hex("#4ade80"), Overlay: hex("#000000b0"), Shadow: hex("#00000080"),
		Radius: ui.Px(6), FocusWidth: ui.Px(2), FontSize: ui.Px(14),
	}
}

// Class names the kit's widgets set; rules and focus helpers key on them.
const (
	// FocusableClass marks elements that take keyboard focus as kit controls.
	FocusableClass = "kit-focusable"
	// DefaultFocusClass marks the element [FocusDefault] prefers.
	DefaultFocusClass = "kit-default-focus"
)

type tokenName struct {
	css string
	col func(*Tokens) *ui.Color
}

var colorTokens = []tokenName{
	{"--kit-bg", func(t *Tokens) *ui.Color { return &t.Background }},
	{"--kit-panel", func(t *Tokens) *ui.Color { return &t.Panel }},
	{"--kit-raised", func(t *Tokens) *ui.Color { return &t.Raised }},
	{"--kit-field", func(t *Tokens) *ui.Color { return &t.Field }},
	{"--kit-hover", func(t *Tokens) *ui.Color { return &t.Hover }},
	{"--kit-active", func(t *Tokens) *ui.Color { return &t.Active }},
	{"--kit-select", func(t *Tokens) *ui.Color { return &t.Selection }},
	{"--kit-border", func(t *Tokens) *ui.Color { return &t.Border }},
	{"--kit-text", func(t *Tokens) *ui.Color { return &t.Text }},
	{"--kit-muted", func(t *Tokens) *ui.Color { return &t.TextMuted }},
	{"--kit-accent", func(t *Tokens) *ui.Color { return &t.Accent }},
	{"--kit-accent-text", func(t *Tokens) *ui.Color { return &t.AccentText }},
	{"--kit-danger", func(t *Tokens) *ui.Color { return &t.Danger }},
	{"--kit-danger-text", func(t *Tokens) *ui.Color { return &t.DangerText }},
	{"--kit-focus", func(t *Tokens) *ui.Color { return &t.Focus }},
	{"--kit-ok", func(t *Tokens) *ui.Color { return &t.Success }},
	{"--kit-overlay", func(t *Tokens) *ui.Color { return &t.Overlay }},
	{"--kit-shadow", func(t *Tokens) *ui.Color { return &t.Shadow }},
}

// Theme builds the style sheet for the tokens: the token definitions on
// ":root" and the rules that style every kit widget from them.
func Theme(t Tokens) *ui.StyleSheet {
	sh := ui.NewStyleSheet()
	must := func(sel string, f func(*ui.Style)) {
		if err := sh.Rule(sel, f); err != nil {
			panic(err) // selectors in this file are constants
		}
	}
	must(":root", func(s *ui.Style) {
		for _, n := range colorTokens {
			s.Token(n.css, ui.ColorValue(*n.col(&t)))
		}
		s.Token("--kit-radius", ui.LengthValue(t.Radius))
		s.Token("--kit-focus-width", ui.LengthValue(t.FocusWidth))
		s.Token("--kit-font-size", ui.LengthValue(t.FontSize))
		s.Var("color", "--kit-text", ui.StyleValue{})
		s.Var("font-size", "--kit-font-size", ui.StyleValue{})
	})
	must("Button, Toggle, Tab, HeaderCell", func(s *ui.Style) {
		s.Padding(ui.Px(8), ui.Px(16)).AlignItems(ui.AlignCenter).JustifyContent(ui.AlignCenter).Cursor(ui.CursorHand)
		s.Var("background-color", "--kit-raised", ui.StyleValue{})
		s.Var("border-top-left-radius", "--kit-radius", ui.StyleValue{})
		s.Var("border-top-right-radius", "--kit-radius", ui.StyleValue{})
		s.Var("border-bottom-right-radius", "--kit-radius", ui.StyleValue{})
		s.Var("border-bottom-left-radius", "--kit-radius", ui.StyleValue{})
	})
	must("Button:hover, Tab:hover, HeaderCell:hover", func(s *ui.Style) { s.Var("background-color", "--kit-hover", ui.StyleValue{}) })
	must("Button:active", func(s *ui.Style) { s.Var("background-color", "--kit-active", ui.StyleValue{}) })
	must("Button.primary, Button.pressed", func(s *ui.Style) {
		s.Var("background-color", "--kit-accent", ui.StyleValue{})
		s.Var("color", "--kit-accent-text", ui.StyleValue{})
	})
	must("Button.danger", func(s *ui.Style) {
		s.Var("background-color", "--kit-danger", ui.StyleValue{})
		s.Var("color", "--kit-danger-text", ui.StyleValue{})
	})
	must("Button.flat", func(s *ui.Style) { s.Background(ui.Transparent) })
	must(":disabled", func(s *ui.Style) { s.Opacity(0.5).Cursor(ui.CursorNotAllowed) })
	must("."+FocusableClass+":focus", func(s *ui.Style) {
		s.Var("outline-color", "--kit-focus", ui.StyleValue{})
		s.Var("outline-width", "--kit-focus-width", ui.StyleValue{})
	})
	must("TextInput", func(s *ui.Style) {
		s.Padding(ui.Px(6), ui.Px(10)).Cursor(ui.CursorText).Border(ui.Px(1), ui.Black)
		s.Var("background-color", "--kit-field", ui.StyleValue{})
		s.Var("border-color", "--kit-border", ui.StyleValue{})
	})
	must("TextInput .hint", func(s *ui.Style) { s.Var("color", "--kit-muted", ui.StyleValue{}) })
	must("TextInput .selection", func(s *ui.Style) { s.Var("background-color", "--kit-select", ui.StyleValue{}) })
	must("TextInput .caret", func(s *ui.Style) { s.Var("background-color", "--kit-text", ui.StyleValue{}) })
	must("Card, Dialog > .panel, Dropdown > .popup", func(s *ui.Style) {
		s.Padding(ui.Px(16)).Border(ui.Px(1), ui.Black)
		s.Var("background-color", "--kit-panel", ui.StyleValue{})
		s.Var("border-color", "--kit-border", ui.StyleValue{})
	})
	must("ListRow.selected, Option.selected", func(s *ui.Style) { s.Var("background-color", "--kit-select", ui.StyleValue{}) })
	must("ListRow:hover", func(s *ui.Style) { s.Var("background-color", "--kit-hover", ui.StyleValue{}) })
	must("Progress > .fill, Slider > .fill", func(s *ui.Style) { s.Var("background-color", "--kit-accent", ui.StyleValue{}) })
	return sh
}

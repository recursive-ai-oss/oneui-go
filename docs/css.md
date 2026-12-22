# CSS in components

A component stylesheet (`Name.css`), a `style` attribute and a `style:` directive are checked when `oneui generate` runs.

## Properties and values

[css-properties.md](css-properties.md) lists the properties. An unknown one is `OUI0101`, with the closest name. Custom properties (`--x`) take any value.

A value is matched against the property's value definition in the CSS specifications (CSS Values 4 syntax). One that does not match is `OUI0102`, with the definition and, for a misspelt keyword, the nearest one. Most of these are warnings, and errors with `oneui generate -strict`. Always an error: an empty value, unbalanced parentheses or quotes, and an unknown keyword of a property such as `flex-direction` or `box-sizing`, whose keywords earlier versions already checked. What is not known at build time passes: values with `var()`, `env()`, `attr()` or another substitution function, bound values, vendor keywords, and the arguments of math and color functions.

## Selectors

Type, class, id, attribute and combinators; `:global(...)` for what should not be scoped; and these.

- Pseudo-classes: `:active :any-link :autofill :buffering :checked :default :defined :disabled :empty :enabled :even-less-good :first-child :first-of-type :focus :focus-visible :focus-within :fullscreen :heading :hover :in-range :indeterminate :invalid :last-child :last-of-type :link :local-link :modal :muted :only-child :only-of-type :open :optimum :optional :out-of-range :paused :picture-in-picture :placeholder-shown :playing :popover-open :read-only :read-write :required :root :scope :seeking :stalled :suboptimum :target :target-current :target-within :user-invalid :user-valid :valid :visited :volume-locked`
- With an argument: `:not() :is() :where() :has() :nth-child() :nth-last-child() :nth-of-type() :nth-last-of-type() :lang() :dir() :state()`
- Pseudo-elements: `::before ::after ::first-line ::first-letter ::marker ::placeholder ::selection ::backdrop ::file-selector-button ::spelling-error ::grammar-error ::slider-thumb ::slider-track ::slider-fill`
- Scroll controls (CSS Overflow 5): `::scroll-button(up|down|left|right|block-start|block-end|inline-start|inline-end|prev|next|*)`, `::scroll-marker`, `::scroll-marker-group`; `:enabled` and `:disabled` may follow a scroll button, `:target-current` a scroll marker.

Only `::before::marker` and `::after::marker` chain. After a pseudo-element only `:hover :active :focus :focus-visible :focus-within :target :target-within` may follow.

A rule for `::selection`, `::spelling-error`, `::grammar-error`, `::marker`, `::first-line`, `::first-letter` or `::placeholder` takes only the properties CSS Pseudo-Elements 4 and CSS Lists 3 apply to it (`OUI0104`).

## Nesting

Rules may nest (CSS Nesting 1), with `&` or relative selectors such as `> .b`, and may hold `@media`, `@supports`, `@container` and `@layer` blocks. The generator writes the plain rules they stand for and scopes each on its resolved selector:

```css
.card { .title { &:hover { color: red; } } }
```

styles the hovered `.title` inside `.card`.

## At-rules

`@media`, `@supports`, `@layer`, `@keyframes`, `@font-face`, `@container` (size features and `style()` on custom properties; `OUI0105`), `@property` and `@counter-style` (`OUI0106`). Others are `OUI0103`; `@scope` and `@starting-style` among them, which the renderer does not apply.

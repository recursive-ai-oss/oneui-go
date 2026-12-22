# Changelog

## 1.2.0 — 2026-12-22

### Added

- Passing attributes through a component. Mark one HTML element of a template with the bare attribute `forward-attrs` and a caller writes on the component tag anything the component does not declare as a parameter: `class` and `class:x` (added to the element's own classes), `style` and `style:prop` (the caller's declaration wins), `id`, `data-*`, `aria-*` and any attribute of that element, `on:` listeners and `bind:value` / `bind:checked`. All of it is checked against the element at generate time: `OUI0088` for a misplaced marker (one element per component, not inside `each`), `OUI0089` for an attribute the element does not have or one that differs from a parameter only in case. A name the caller writes belongs to the caller for as long as the element lives: the component's own binding of it stops writing. Classes are each side's own, so one both set stays until both drop it. `RenderHTML` writes the same markup.
- `<window on:...>` and `<document on:...>`: listeners on the page's window and document, which create no node and live as long as the part of the template that holds them (`OUI0087` for other attributes or content). `changeset.WindowNode` and `DocumentNode` (`-1` and `-2` in JSON) name them in change-set protocol 5 (`changeset.VersionGlobal`): a set is version 5 only when it adds or removes such a listener, so sinks of versions 3 and 4 keep working until an application uses one. The reference document raises them with `RaiseOnWindow` and `RaiseOnDocument` (and events of nodes bubble to them), answers `WindowListens` and `DocumentListens`, and `changeset.Event` has `InnerWidth`, `InnerHeight` and `Hidden`. The browser backend listens on the real window and document.
- Callback parameters may be written with pointer, slice and imported types (`{func(n *Note) { Open(n) }}`), and a component of another package may take callbacks of its own types.
- Named string types as parameters: text with bindings (`Look="tone-{Kind}"`) converts, and a value of a named string, bool or number type can be shown, used as a class condition or bound with `bind:value`.
- `touch-action` in component stylesheets.
- CSS values are checked against each property's value definition in the CSS specifications (`OUI0102`): `width: banana`, `color: #xyz`, `position: stickyy`, `margin: 10pxx`, with the nearest keyword suggested. See [docs/css.md](docs/css.md). `template.CheckValue`.
- CSS Nesting in component stylesheets, flattened and scoped by the generator; `@container` queries (`OUI0105`), `@property` and `@counter-style` rules (`OUI0106`).
- The pseudo-classes and pseudo-elements of the renderer, the scroll controls of CSS Overflow 5 among them, and `OUI0104` for a property that does not apply to the pseudo-element a rule styles. `template.Lint`.
- The properties the renderer computes: logical properties, `container`, `content-visibility`, `user-select`, scroll snapping and the rest of [docs/css-properties.md](docs/css-properties.md).
- `<iframe>` in templates, its fixed values checked (`OUI0090`); `command`, `commandfor`, `closedby`, `popovertarget` on inputs, `autocorrect` and the other attributes of the HTML Standard that were missing. HTML attribute names are read without regard to case.
- A `<canvas>` `width` or `height` that is not a whole number is reported (`OUI0086`).
- `oneui generate -strict` (`gen.Input.Strict`) makes errors of the warnings listed under Changed.
- `ui.CursorShape` has every keyword of CSS UI 4 (`CursorAuto`, `CursorNone` ... `CursorZoomOut`), and `ParseCursorShape` also reads CSS keywords.
- A warning (`OUI0051`) for an `each` key that reads neither the item nor the index, so every row has the same key.
- For generated code: `rt.ClassSet`, `rt.ParseInt`, `rt.ParseUint`, `rt.ListenValue`, `rt.ListenChecked`, `rt.ForwardSlot`, `rt.ForwardStyle`, `rt.ForwardAttr`, `Scope.Classes`, `Scope.OnClasses`, `Scope.Forward`, `Scope.Forwards`, `Scope.ForwardsAttr`, `rt.Target`, `HTML.NewTarget`, `HTML.Forward` and `HTML.Target`.
- Events: `beforeinput`, the composition, clipboard, drag, touch, pointer, selection, media and other events of the HTML Standard's event index, with their data on `oneui.Event` (`changeset.DataTransfer`, `TouchLists`, pointer, wheel, key and input fields). `changeset.IsCancelable`.
- Dialogs, popovers and fullscreen from component code: methods of `ElementRef` and `Context`, change-set protocol 6 (`changeset.VersionTopLayer`), `changeset.ElementStates`, `oneui.ErrNotSupported` and `ErrInvalidState`, `:modal` and `:popover-open` in the reference document.
- Audio, video and picture-in-picture from component code: `ElementRef.Media`, `changeset.MediaHost` and `Context.SetMediaHost`.
- The reference document raises `Paste`, `Copy`, `Cut`, `Compose`, `Drag`, `Touch`, `Wheel` and `SelectionChange`.
- The browser host answers element state and media calls, and lets a canvas drawing package reach a component's `<canvas>` (`Host.CanvasElement`).
- [docs/running.md](docs/running.md).

### Changed

- The initial `cursor` of the `ui` package is `auto`: `Computed().Get("cursor")` returns `auto` for an element with none, where it returned `default`. `Tree.Cursor` resolves it and never returns `CursorAuto`: the text beam over a text field, where it returned `CursorDefault`, and the arrow elsewhere.
- `changeset.MaxVersion` is deprecated and keeps its 1.1 value, 4: a backend of your own that compares with it refuses the newer sets. Compare with `VersionTyped`, `VersionGlobal` or `VersionTopLayer`.
- A change set carries the lowest version that covers it, so sets that 1.1 stamped 3 may now be 1 or 2.
- Removing the focused element now raises `blur` and `focusout` at it, and its handlers run (1.1 dropped them). A handler that saves on blur also runs when your own code removes the field, such as when Escape cancels an edit: set a flag before removing it, and check the flag in the handler. A handler added with `AddListener` may run after its component is disposed.
- These events no longer bubble, as their specifications say: `mouseenter`, `mouseleave`, `pointerenter`, `pointerleave`, `load`, `error`, `toggle`, `resize`, `close`, `cancel` (a file input's still does), `beforetoggle`, `command`, `contextlost`, `contextrestored`, `cuechange`, `scrollend`, `abort`, `canplay`, `canplaythrough`, `durationchange`, `emptied`, `ended`, `loadeddata`, `loadedmetadata`, `loadstart`, `pause`, `play`, `playing`, `progress`, `ratechange`, `seeked`, `seeking`, `stalled`, `suspend`, `timeupdate`, `volumechange` and `waiting` (and `readystatechange` on the document). A parent that listened for one of them no longer hears its children's: listen on the element itself, or for the bubbling `mouseover` and `mouseout` in place of `mouseenter` and `mouseleave`, and `pointerover` and `pointerout` in place of `pointerenter` and `pointerleave`. In a browser they did not bubble in 1.1 either; the hosts now agree.
- The reference document's `Input` raises `beforeinput` first and changes nothing when a handler prevents it.
- A page's own copy of `oneui-browser.js` must be the one of this release; an older one is refused with `browser.ErrScript`.
- Checks that would reject a template 1.1 accepted are warnings, and errors with `-strict`: a CSS value that does not fit its property (an unknown `cursor` among them), a pseudo-class, pseudo-element or `&` where nothing would apply it, a property a pseudo-element does not take, an `@word` line at the top of a template that would show as text (`OUI0085`; write `&#64;` for a literal `@`), and a canvas size the browser ignores.
- An `.html` file with no component of its name, which stopped the build with `OUI0001`, is no longer a diagnostic, so a plain HTML file can sit in the package. `oneui generate` prints a note for one named like a component, in case the name is misspelt; `-strict-templates` (`gen.Input.StrictTemplates`) makes it `OUI0001` again.
- The error for a duplicate `each` key names the two rows and the key. It still wraps `oneui.ErrDuplicateKey`, and the list keeps the rows it showed.
- A `ui.TextMeasurer` must not keep the `*TextStyle` it is given after the call returns.

### Fixed

- A named string, bool or number value in text, an attribute or a two-way binding, and a two-way binding to an integer type other than `int`, generated Go that did not compile.
- A two-way binding to an unsigned value shows and reads the whole range of its type.

### Performance

- A keyed list costs what changed: rows are matched from both ends, and a state change walks no row whose bindings do not read it.
- An update no longer copies the list of nested scopes, so a long list with `Same` or plain items updates one row without allocating per update.
- A `ui` tree that did not change style or structure lays out without allocating, and `Frame` allocates a handful of times instead of several times per element.

## 1.1.0 — 2026-12-06

### Added

- Typed custom elements. A struct marked `//oneui:element x-name` describes a custom element: its fields are properties, its `oneui.Signal[T]` fields are events, `//oneui:slot` lines name its slots. `oneui generate` then checks the element (`OUI0081` property, `OUI0082` event, `OUI0083` value type, `OUI0084` slot, a warning in the new `gen.Result.Warnings`), and `ref` takes a `oneui.ProxyRef[T]`. New: `oneui.Signal`, `ProxyRef`, `ElementProxyHost`, `WithElementProxies`, `Context.ElementProxies`, `ErrNoProxyHost`, `ErrProxyType`, and `Context.SetPropertyText`, `SetPropertyBool`, `SetPropertyNumber`, `SetPropertyNull` (use `SetProperty` for the text of `value` and `checked`, the typed setters for a custom element's properties). `Signal.Raise` skips a handler unsubscribed earlier in the same raise (the row a click handler removes no longer sees its other subscribers run); an event without an argument is `Signal[struct{}]` raised with `Raise(struct{}{})`. A mount that cannot get an element's proxy returns a `*oneui.MountError` (`Node`, `Tag`, `Err`; `errors.Is` reaches `ErrNoProxyHost` or `ErrProxyType`); the component is mounted then, as the error text and `Context.Mount` say. `ProxyRef` is flagged for `go vet`'s copylocks check. `Context.ReportMount(node, tag, err)`, `ProxyRef.Bind` and `ProxyRef.SetProxy` are plumbing for generated code, outside the compatibility promise like package `rt`.
- Change-set protocol 4: a `SetProperty` may carry `Change.ValueKind` and `Change.Number` so a script host sets a boolean, number or null. A set is version 4 only when it has one; every other set stays version 3. The wire follows the other OneUI implementations' public description: `Null` carries the text `null`, a `Boolean` has `Number` 1 or 0, and the members of a typed change always agree (a decoder derives a number's `Value` and a boolean's `Number`, and refuses a boolean that is not `true` or `false`, so two sinks never read two values; the reference document applies the same check). New: `changeset.VersionTyped`, `MaxVersion`, `ValueKind` (`ValueNone`, `ValueNull`, `ValueText`, `ValueBool`, `ValueNumber`), `FormatNumber`, `NewSetPropertyNull`, `NewSetPropertyText`, `NewSetPropertyBool`, `NewSetPropertyNumber`, `Change.MinVersion`, `ChangeSet.MinVersion` (a producer that builds sets by hand stamps `Version: changes.MinVersion()`), `Change.CheckValue` and `ChangeSet.Check`. Both encoders leave the typed members out of a set below version 4, so binary and JSON mean the same; `Check` and `MarshalJSON` report such a set instead of dropping the change silently. A set of version 4 makes a sink that reads only version 3 refuse the whole set, as for any version it does not know: that is the intended fail-safe, and a typed write exists only when an application uses typed custom element properties, which need a host that reads version 4. The browser script reads version 4.
- Generated setters (`SetX`, `NotifyXChanged`) can be called from template statements and callbacks: `OnPick="{func(v string) { SetName(v) }}"`.
- Custom elements in templates. A tag that is a valid custom element name (`<x-chart>`: a lower-case letter first, a hyphen, no upper case, not one of the names HTML reserves, such as `font-face`) becomes an element of that name with its children in the light DOM. Its attributes are not checked, `on:` takes any event name (`on:value-changed`), and `class:`, `style:` and `slot` work as on any element. Another hyphenated tag is the new error `OUI0080`. A tag with no hyphen is still `OUI0010`.
- `style:color="red"`: a `style:` directive accepts a plain value without braces; it is the same as writing the property in a static `style` attribute.
- `oneui.Registry`, `oneui.NewRegistry` and `oneui.DefaultRegistry`: a table of top-level components by custom element tag, for a host that defines the elements itself. `Define`, `IsDefined`, `Create` and `Tags` (sorted byte-wise); safe for use from many goroutines, and when several define one tag exactly one succeeds. Errors are values: `ErrInvalidTag`, `ErrTagDefined`, `ErrNilFactory` and `ErrNotDefined` wrap the new `ErrInvalidArgument`, and `ErrFactoryResult` wraps `ErrInvalidOperation`, so one `errors.Is` covers each family.
- `oneui.RowItem`: an item type (the method may be on the type or a pointer to it; a list of pointers has none and is always read again) with a `Same(previous) bool` method lets an `each` block skip the rows whose item did not change, as a list of plain value types already does. A list of 2000 structs that hold a slice, with one row edited, updates about twice as fast and without one allocation per row. Without the method nothing changes: such rows are read again on every update.
- Types from other packages. A state field, parameter or list may name a struct declared in another package of the module (`Blocks []md.Block`, `*md.Block`), and an `each` can nest over its fields. `oneui generate` finds the packages to read from the imports of the component package. `gen.Library.TypesOnly` does the same for callers of the `gen` package; the reload build carries the sources of such packages.
- Pointers to structs as state and parameters (`Conf *Config`), as list items (`[]*Note`) and in templates (`{Conf.Name}`, `{Conf != nil}`). A pointer is compared by address: call `NotifyConfChanged` after changing what it points to. A list of a type the generator cannot model is now `OUI0005`; before, it produced Go that did not compile.
- `ref="{n.Box}"` in an `each` block binds an `ElementRef` field of the row's item, one reference per row. The items must be pointers (`[]*Note`), so the reference is the one in your list; for a list of values it is `OUI0070`.
- `gen.Diagnostic.Warning` marks the diagnostics of `gen.Result.Warnings`; `HasErrors` and `Err` still ignore warnings, so a tool that reports problems prints both lists, as `oneui generate` does.
- The reference document raises a `scroll` event at an element whose scroll offsets a `ScrollTo`, `ScrollBy` or `ScrollIntoView` change moved.
- Templates can call exported methods of the row type inside an `each` block: `{r.IsHeader()}`, `{r.Label("> ")}`. The same rules as for the component's own methods apply (arguments checked against the parameters, a single result usable as a value); an unknown method is `OUI0031`, a wrong argument is `OUI0032`.
- Stylesheets accept `font-variant-numeric` with the values of CSS Fonts 4 section 6.7 (`normal`, `lining-nums`, `oldstyle-nums`, `proportional-nums`, `tabular-nums`, `diagonal-fractions`, `stacked-fractions`, `ordinal`, `slashed-zero`).
- Callback parameters can take arguments: a field `OnPick func(string)` or `OnFlag func(bool)` is set with `OnPick="{func(v string) { Pick(v) }}"`, naming each argument and writing its type as the field does. `func()` callbacks work as before. Parameters can also be of a named type whose underlying type is a predeclared one (`type Variant string`): a literal such as `Variant="outline"` is accepted, and an expression must have that same type.
- Template reload (`oneui_reload`) can run handlers that are unexported methods (`on:click="click"`): the generated registration lists them. Generated files from earlier versions keep working but cannot call such handlers; run `go generate` again.
- Template reload registers a `main` package under the path its types report at run time, so a program needs no hand-written registration of its own components.

### Changed

- `changeset.Version` (3) is no longer the highest version a sink can see: a set that uses a typed property value is version 4. Use `changeset.MaxVersion` as the upper bound; code that compares against `Version` still fails safe on a version 4 set.

### Fixed

- Template reload for a component declared in `package main` (the shape of a small app) rendered blank and reported `reload: package main is not registered`: a running program's types report `main` as their package path, not the import path the generated code registers under. The package is now filed under both, and `examples/mainpkg` runs a built `main` program through a reload. The error for a package that is not registered now says to run `oneui generate` again and build with `-tags oneui_reload`.
- `changeset.BubblesNot("scroll")` is true: a `scroll` event of an element does not bubble (CSSOM View). Nothing in the reference document raised `scroll` before, so no program saw the old answer; the function takes the type only, so a `scroll` of the document, which does bubble to the window, cannot be told apart.

## 1.0.1

### Fixed

- Form submission in the reference document. A click on a submit button (a `button` of type `submit` or with no type or an unknown one, an `input` of type `submit` or `image`) now submits its form owner: the form's `submit` event is raised, bubbles, and can be cancelled, as in the HTML Standard. The form owner follows the `form` attribute; disabled controls and fieldsets, `type=button` and `type=reset` never submit; a `required` control without a value blocks submission (its `invalid` event is raised and it takes focus) unless the submitter has `formnovalidate` or the form has `novalidate`. Enter in a text-like field submits implicitly: through a click on the form's first submit button, or directly when the form has at most one such field and no submit button. Enter or Space on a focused submit button, and a click on a label for one, submit too. The click and the submit run as one user action, so they commit as one change set. `invalid` is now reported as an event that does not bubble (`changeset.BubblesNot`).
- Browser backend: forms submit natively, so handlers see the browser's own `submit` event once; the bridge cancels the submission's navigation for a form with no `action`, so a form with `on:submit` no longer reloads the page.

### Added

- `oneuitest.Page.Press(selector, key)`.

## 1.0.0 — 2026-12-05

The API as it stands for 1.0.

### HTML rendering

- `oneui generate` writes a `RenderHTML(w io.Writer) error` method on every component with a template, and `oneui.RenderHTML(w, c)` calls it for any `oneui.Component` (`oneui.HTMLRenderer` is the interface, `oneui.ErrNotRenderable` the error, tested with `errors.Is`). It writes the markup for the component's current state without nodes or change sets, for first paint and server-side rendering. The output is the reference document's serialisation after a mount, with a two-way binding's DOM property written as the HTML attribute with the same meaning (`value`, `checked`; a textarea's value as content), and U+00A0 written as the character. `oneui.HTMLRenderer` documents what it contains and when to mount instead.

### Performance

- Mounting a list roughly halves its allocations and time, and updating one row of a long keyed list no longer visits the others: a row whose item (a value type) and index are unchanged skips its row bindings, and a list whose keys did not change skips the reconcile. Rows and bindings take one allocation each, the context swaps its two change buffers instead of copying, and the reference document keeps nodes in a dense table. No API or protocol change.

### Packages

- `oneui`: the component runtime. `Component` is sealed on purpose: embed `Base` and implement `Build` and `Update`.
- `oneui/oneuitest`: `Mount(t, component)` mounts a component in the reference document with a manual clock and returns a `Page` with `Click`, `Type`, `Text`, `HTML` and `Advance`. Each action applies what the component did and fails the test on an error.
- `oneui/changeset`: change-set protocol 3, JSON and binary encodings, a constructor for each change kind (`NewSetText`, `NewInsert`, ...), bounded decoders (`Limits`).
- `oneui/dom`: the reference document with selector and accessibility queries. `dom.New(dom.WithMaxCommits(n))`; `Query` returns an error wrapping `ErrNotFound` when nothing matches; a `*Node` has `Click`, `Input`, `Dispatch` and `SetBox`.
- `oneui/template`: the template and stylesheet parser. `Parse`, `ParseCSS` and `ParseInline` return `error`; `*template.Error` wraps `ErrSyntax`, `ErrorList` holds several, `Errors(err)` lists them.
- `oneui/gen` and the `oneui` command: `gen` is `Generate`, `Input`, `Result`, `Diagnostic` and `GeneratedMark`. `Diagnostic` is an error (`File`, `Line`, `Col`, `Msg`, `ID`); `Result.Err()` joins them and wraps `ErrDiagnostics`; a Go syntax error in a source file is returned as a `*Diagnostic` with an empty ID. The command prints every problem as `file:line:col: ...` and exits 0, 1 or 2 (see `go doc ./cmd/oneui`).
- `oneui/reload`: `Template`, `Result`, `Status`, `Cause` and `Available`, for template reload in programs built with the `oneui_reload` tag.
- `oneui/rt` and `oneui/rt/reload`: support code that generated files call. Outside the compatibility promise and versioned with the generator: generated files check `rt.RuntimeVersion` at start-up and stop with a message to run `go generate` again when it differs.
- `oneui/ui` and `oneui/ui/kit`: the engine-free retained UI tree and the widget kit.
- `oneui/browser` (`GOOS=js GOARCH=wasm`): the browser backend. `browser.Glue()` returns the bundled script.

### Names and shapes

- `oneui.NodeID` names a node; `oneui.Append` (0) as the "before" argument places a node last. Arguments are `(parent, child, before)` everywhere, including `Base.Mount` and `Context.MountAt`.
- `oneui.ElementRef` is the type of `ref="{Name}"` fields.
- Handlers take `*oneui.Event`; there are no per-kind event types.
- `Rect` and `Size` fields are `X, Y, W, H` and `W, H` in `changeset` and `ui`.
- `oneui.WithErrorHandler` receives problems the context cannot return to a caller (`browser.WithErrorHandler` likewise).
- `Scheduler.Schedule` returns a `*Timer`; `Timer.Stop` reports whether it stopped the call, like `time.Timer`. `Loop.Post` returns false once the loop is closed.
- `oneui.New` connects a sink that has `SetDispatcher` (the reference document, the browser host) to the context.
- `Context.Batch(fn)` is the only way to batch. `Base.Runtime` and `Base.SetRuntime` hold generated code's update scope.
- `oneui.Format` is `rt.Format`; `ScrollAlign` is the scroll alignment of `ScrollIntoView`.
- `ui`: `Element.SetAcceptsText` and `AcceptsText`, `IDSelector`, `Element.TextContent`, `BoxSizingBorder` and `BoxSizingContent`, `Tree.SetValue` and `Tree.Value`.
- `ui/kit`: constructors take required arguments positionally and the rest as options (`kit.ID`, `kit.Kind`, `kit.Placeholder`, `kit.Horizontal`, `kit.ShowValue`, `kit.Danger`, `kit.OnCancel`, `kit.ConfirmText`, `kit.CancelText`); lists and tables take `ListOptions` and `TableOptions`. Clipboards belong to a `Host` (`kit.WithClipboard`, `Host.SetTreeClipboard`); there is no package-level clipboard.

### Generated code

The generated files use named state-bit constants, role-named parameters (`parent`, `before`), `oneui.Append`, and no empty import. Setters of types Go cannot compare say they always update.

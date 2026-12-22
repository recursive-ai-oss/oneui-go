# Events, dialogs, media and canvas

What a mounted component can hear and do, and what a backend of your own has to read.

## Events

`on:<type>="Handler"` listens for a DOM event. Every handler receives the one `oneui.Event`; a program that wants a narrower name declares it (`type PointerEvent = oneui.Event`) and the generator checks it against the event. A `MouseEvent` handler may also take pointer, wheel and drag events, and `DomEvent` or `Event` anything.

| Payload name | Types | Fields, besides `Type`, `Target`, `CurrentTarget` |
|---|---|---|
| `MouseEvent` | `click` `dblclick` `auxclick` `contextmenu` `mousedown` `mouseup` `mousemove` `mouseover` `mouseout` `mouseenter` `mouseleave` | `Button`, `Buttons`, `Detail`, `ClientX/Y`, `PageX/Y`, `OffsetX/Y`, `ScreenX/Y`, `RelatedTarget`, `Modifiers` |
| `PointerEvent` | `pointerdown` `pointerup` `pointermove` `pointerover` `pointerout` `pointerenter` `pointerleave` `pointercancel` `gotpointercapture` `lostpointercapture` | the mouse fields, `PointerID`, `PointerType`, `IsPrimary`, `Width`, `Height`, `Pressure`, `TangentialPressure`, `TiltX/Y`, `Twist`, `AltitudeAngle`, `AzimuthAngle` |
| `WheelEvent` | `wheel` | the mouse fields, `DeltaX/Y/Z`, `DeltaMode` |
| `KeyboardEvent` | `keydown` `keyup` `keypress` | `Key`, `Code`, `Repeat`, `IsComposing`, `Location`, `Modifiers` |
| `InputEvent` | `beforeinput` `input` `change` | `Value`, `Checked`, `InputType`, `Data`, `IsComposing`, `DataTransfer` |
| `CompositionEvent` | `compositionstart` `compositionupdate` `compositionend` | `Data` |
| `ClipboardEvent` | `copy` `cut` `paste` | `DataTransfer` |
| `DragEvent` | `dragstart` `drag` `dragenter` `dragover` `dragleave` `drop` `dragend` | the mouse fields, `DataTransfer` |
| `TouchEvent` | `touchstart` `touchmove` `touchend` `touchcancel` | `TouchLists`, `Modifiers` |
| `FocusEvent` | `focus` `blur` `focusin` `focusout` | `RelatedTarget` |
| `ResizeEvent` | `resize` on `<window>` | `InnerWidth`, `InnerHeight` |
| `VisibilityChangeEvent` | `visibilitychange` on `<window>` and `<document>` | `Hidden` |
| `DomEvent` | the other events of the HTML Standard: forms, dialogs, popovers, selection, media, animations, transitions, fullscreen, picture-in-picture | |

`changeset.BubblesNot` and `changeset.IsCancelable` say which types bubble and which `PreventDefault` means something for, as the specification of each type does. The focused element of a subtree that is removed still receives `blur` and `focusout`, also when your own code removed it: a handler that saves on blur needs a flag to tell that case apart.

A `DataTransfer` carries the data of a drag, a clipboard event or a paste into a form control: `Data`, `SetData`, `ClearData`, `Types`, `Files`, `EffectAllowed` and `DropEffect`. A `copy` or `cut` handler fills it and calls `PreventDefault`; a `dragstart` handler fills it; a `dragover` handler that calls `PreventDefault` accepts the drop. In a browser a file's content arrives after the handler returns, so read it on a goroutine of its own.

The reference document raises what a user would, in a browser's order: `Click`, `Press`, `Input`, `Paste`, `Copy`, `Cut`, `Compose`, `Drag`, `Touch`, `Wheel`, `SelectionChange`, and `Dispatch` for any event.

## Dialogs, popovers and fullscreen

An `ElementRef` has `ShowModal`, `Show`, `Close`, `CloseValue`, `ReturnValue`, `IsDialogOpen`, `ShowPopover`, `HidePopover`, `TogglePopover`, `ForcePopover`, `IsPopoverOpen`, `RequestFullscreen`, `ExitFullscreen` and `State`; `oneui.Context` has the same for a node id. The cases HTML makes exceptions are errors wrapping `oneui.ErrNotSupported` or `oneui.ErrInvalidState`, and a call that would change nothing records nothing.

## Audio and video

`ref.Media()` drives an `<audio>` or `<video>` element: `State`, `Play`, `Pause`, `Load`, `Seek`, `FastSeek`, the volume, muting, rate, loop and pitch setters, fullscreen, picture-in-picture and `CanPlayType`. Listen to the element's events for what happens. The reference document models a clip of 60 seconds with no clock.

## Canvas

This module has no drawing calls. To draw on a component's `<canvas>`, use the canvas package of [oneapp](https://recursiveai.org/go/oneapp), whose `canvas.Of(ctx, ref)` returns the element's context in a native window, in its browser host and in the browser host of this module.

## Backends of your own

A backend is a `changeset.Sink`. It reads change sets up to the version it implements and refuses a higher one; a set carries the lowest version that covers what it holds.

| Version | Constant | Adds |
|---|---|---|
| 1 to 3 | `changeset.Version` (3) | the document mutations, `CreateElementNS`, `Focus`, scrolling |
| 4 | `changeset.VersionTyped` | typed property values |
| 5 | `changeset.VersionGlobal` | `<window>` and `<document>` listeners |
| 6 | `changeset.VersionTopLayer` | dialogs, popovers, fullscreen |

Compare with these names. `changeset.MaxVersion` is deprecated and stays at 4, so a backend written for release 1.1 refuses the newer sets with its own error. Three optional interfaces let a backend do more: `changeset.Queries` (layout and focus), `changeset.ElementStates` (dialog, popover and fullscreen state; without it commands are recorded unchecked) and `changeset.MediaHost`.

A page that loads `oneui-browser.js` itself must serve the one of the release the program is built with. An older script is refused with `browser.ErrScript`; a newer one works.

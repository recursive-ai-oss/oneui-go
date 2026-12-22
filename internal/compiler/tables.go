package compiler

import "strings"

// This file holds the element and attribute tables the template checker uses:
// HTML Standard element index and attribute tables, the SVG elements the
// markup supports and their geometry and presentation attributes.

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// globalAttrs are the HTML global attributes (HTML Standard, "global attributes"), plus the
// template compiler's own `ref`. data-* and aria-* are always allowed (see attrAllowed).
var globalAttrs = words(`accesskey autocapitalize autocorrect autofocus class contenteditable dir draggable enterkeyhint hidden id inert
	inputmode is itemid itemprop itemref itemscope itemtype lang nonce popover role slot spellcheck style tabindex title translate
	writingsuggestions ref`)

// htmlElements maps each supported HTML element to its own attributes.
var htmlElements = func() map[string]map[string]bool {
	m := map[string]map[string]bool{}
	plain := `a abbr address article aside b bdi bdo blockquote button canvas caption cite code colgroup data datalist dd del details dfn
		dialog div dl dt em fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup i ins kbd label legend li main map mark
		iframe menu meter nav ol optgroup option output p picture pre progress q rp rt ruby s samp search section select small span strong sub
		summary sup table tbody td textarea tfoot th thead time tr u ul var video audio br hr input img col wbr source track area`
	for _, e := range strings.Fields(plain) {
		m[e] = map[string]bool{}
	}
	set := func(el, attrs string) {
		if m[el] == nil {
			panic("table: unknown element " + el)
		}
		for _, a := range strings.Fields(attrs) {
			m[el][a] = true
		}
	}
	set("iframe", "allow allowfullscreen height loading name referrerpolicy sandbox src srcdoc width")
	set("a", "download href hreflang ping referrerpolicy rel target type")
	set("area", "alt coords download href hreflang ping referrerpolicy rel shape target")
	set("audio", "autoplay controls controlslist disableremoteplayback crossorigin loop muted preload src")
	set("video", "autoplay controls controlslist crossorigin disablepictureinpicture disableremoteplayback height loop muted playsinline poster preload src width")
	set("blockquote", "cite")
	set("q", "cite")
	set("button", "command commandfor disabled form formaction formenctype formmethod formnovalidate formtarget name popovertarget popovertargetaction type value")
	set("canvas", "width height")
	set("col", "span")
	set("colgroup", "span")
	set("data", "value")
	set("del", "cite datetime")
	set("ins", "cite datetime")
	set("details", "name open")
	set("dialog", "closedby open")
	set("fieldset", "disabled form name")
	set("form", "accept-charset action autocomplete enctype method name novalidate rel target")
	set("img", "alt crossorigin decoding fetchpriority height ismap loading referrerpolicy sizes src srcset usemap width")
	set("input", `accept alpha alt autocomplete capture checked colorspace command commandfor dirname disabled form formaction formenctype formmethod formnovalidate
		formtarget height list max maxlength min minlength multiple name pattern placeholder popovertarget popovertargetaction
		readonly required size src step type value webkitdirectory width`)
	set("label", "for form")
	set("li", "value")
	set("map", "name")
	set("meter", "form high low max min optimum value")
	set("ol", "reversed start type")
	set("optgroup", "disabled label")
	set("option", "disabled label selected value")
	set("output", "for form name")
	set("progress", "max value")
	set("select", "autocomplete disabled form multiple name required size")
	set("source", "height media sizes src srcset type width")
	set("td", "colspan headers rowspan")
	set("th", "abbr colspan headers rowspan scope")
	set("textarea", "autocomplete cols dirname disabled form maxlength minlength name placeholder readonly required rows wrap")
	set("time", "datetime")
	set("track", "default kind label src srclang")
	return m
}()

// forbiddenElements are valid HTML that a component template may not hold
// (OUI0013): scripting, styling, embedding and document structure.
var forbiddenElements = words("script style object embed link meta title head html body base noscript")

// svgElements maps each supported SVG element to its own attributes. Names are case-sensitive.
var svgElements = func() map[string]map[string]bool {
	m := map[string]map[string]bool{}
	def := func(el, attrs string) { m[el] = words(attrs) }
	def("svg", "viewBox preserveAspectRatio x y width height xmlns version")
	def("g", "")
	def("defs", "")
	def("symbol", "viewBox preserveAspectRatio x y width height refX refY")
	def("use", "href x y width height")
	def("path", "d pathLength")
	def("circle", "cx cy r pathLength")
	def("ellipse", "cx cy rx ry pathLength")
	def("rect", "x y width height rx ry pathLength")
	def("line", "x1 y1 x2 y2 pathLength")
	def("polyline", "points pathLength")
	def("polygon", "points pathLength")
	def("linearGradient", "x1 y1 x2 y2 gradientUnits gradientTransform spreadMethod href")
	def("radialGradient", "cx cy r fx fy fr gradientUnits gradientTransform spreadMethod href")
	def("stop", "offset")
	def("clipPath", "clipPathUnits")
	def("mask", "maskUnits maskContentUnits x y width height")
	def("title", "")
	def("desc", "")
	return m
}()

// svgPresentation are the SVG 2 presentation attributes, allowed on every supported SVG element.
var svgPresentation = words(`alignment-baseline baseline-shift clip clip-path clip-rule color color-interpolation
	color-interpolation-filters cursor direction display dominant-baseline fill fill-opacity fill-rule filter flood-color
	flood-opacity font-family font-size font-size-adjust font-stretch font-style font-variant font-weight image-rendering
	letter-spacing lighting-color marker-end marker-mid marker-start mask mask-type opacity overflow paint-order pointer-events
	shape-rendering stop-color stop-opacity stroke stroke-dasharray stroke-dashoffset stroke-linecap stroke-linejoin
	stroke-miterlimit stroke-opacity stroke-width text-anchor text-decoration text-rendering transform transform-origin
	unicode-bidi vector-effect visibility word-spacing writing-mode`)

// svgCommon are the attributes every SVG element takes besides the presentation ones.
var svgCommon = words("class id style tabindex role lang xml:space ref")

// eventPayload maps each DOM event the template may listen for to the kind of payload it carries.
// Every payload is the one oneui.Event; the kind only names the aliases (MouseEvent, KeyboardEvent,
// InputEvent, FocusEvent, DomEvent) a program may declare for its handler parameters, which are
// checked against the event the handler is bound to. The table is also the list of events a
// template may name.
var eventPayload = func() map[string]string {
	m := map[string]string{}
	for _, e := range strings.Fields("click dblclick auxclick contextmenu mousedown mouseup mousemove mouseenter mouseleave mouseover mouseout wheel pointerdown pointerup pointermove pointerenter pointerleave pointerover pointerout pointercancel") {
		m[e] = "MouseEvent"
	}
	for _, e := range strings.Fields("keydown keyup keypress") {
		m[e] = "KeyboardEvent"
	}
	for _, e := range strings.Fields("input change") {
		m[e] = "InputEvent"
	}
	for _, e := range strings.Fields("focus blur focusin focusout") {
		m[e] = "FocusEvent"
	}
	for _, e := range strings.Fields("scroll submit reset select load error toggle resize copy cut paste dragstart drag dragend dragenter dragleave dragover drop touchstart touchmove touchend touchcancel animationstart animationend animationiteration transitionend invalid close cancel") {
		m[e] = "DomEvent"
	}
	return m
}()

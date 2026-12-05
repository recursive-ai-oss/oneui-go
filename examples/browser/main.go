//go:build js && wasm

// Command browser is the counter component running in a web page: the generated component from
// examples/counter, registered as the custom element <x-counter>. Build it with build.sh and open
// index.html through any static file server.
package main

import (
	"log"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/examples/counter"
)

func main() {
	// Every <x-counter> in the page gets its own component, built when the element connects to the
	// document. The initial number comes from the element's start attribute.
	err := browser.Define("x-counter",
		func() oneui.Component { return &counter.Counter{Name: "world"} },
		browser.WithAttributes([]string{"start"}, func(c oneui.Component, name, value string) {
			n := 0
			for _, r := range value {
				if r < '0' || r > '9' {
					n = 0
					break
				}
				n = n*10 + int(r-'0')
			}
			c.(*counter.Counter).SetCount(n)
		}))
	if err != nil {
		log.Fatal(err)
	}
	select {} // the page drives the program from here on
}

//go:build !oneui_reload

package main

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

// reloadDemo does nothing without the oneui_reload tag.
func reloadDemo(*oneui.Context, *dom.Document, *Hello) {}

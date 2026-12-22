package oneui_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// built creates one element under the root and returns a reference to it.
func built(ctx *oneui.Context, tag string, attrs ...string) *oneui.ElementRef {
	var r oneui.ElementRef
	ctx.Batch(func() {
		n := ctx.CreateElement(tag)
		for i := 0; i+1 < len(attrs); i += 2 {
			ctx.SetAttribute(n, attrs[i], attrs[i+1])
		}
		ctx.Insert(oneui.Root, n, oneui.Append)
		r.Bind(ctx, n)
	})
	return &r
}

func ExampleElementRef_ShowModal() {
	doc := dom.New()
	ctx := oneui.New(doc)
	dialog := built(ctx, "dialog")
	ctx.AddListener(dialog.Node(), "close", func(*oneui.Event) {
		v, _ := dialog.ReturnValue()
		fmt.Println("closed with", v)
	})
	if err := dialog.ShowModal(); err != nil {
		fmt.Println(err)
	}
	open, _ := dialog.IsDialogOpen()
	fmt.Println("open", open)
	err := dialog.Show()
	fmt.Println(errors.Is(err, oneui.ErrInvalidState))
	dialog.CloseValue("ok")
	// Output:
	// open true
	// true
	// closed with ok
}

func ExampleElementRef_Media() {
	doc := dom.New()
	ctx := oneui.New(doc)
	video := built(ctx, "video", "src", "clip.mp4")
	ctx.AddListener(video.Node(), "play", func(*oneui.Event) { fmt.Println("playing") })
	media := video.Media()
	if err := media.Play(); err != nil {
		fmt.Println(err)
	}
	media.Seek(12)
	s, _ := media.State()
	fmt.Println(s.CurrentTime, s.Paused)
	// Output:
	// playing
	// 12 false
}

func ExampleElementRef_TogglePopover() {
	doc := dom.New()
	ctx := oneui.New(doc)
	tip := built(ctx, "div", "popover", "")
	tip.TogglePopover()
	open, _ := tip.IsPopoverOpen()
	fmt.Println(open)
	// Output: true
}

// The focused element of a removed subtree hears that it lost focus, whether
// its listeners were removed first or left to go with the node.
func TestRemovingTheFocusedElementRaisesBlur(t *testing.T) {
	for _, removeFirst := range []bool{false, true} {
		doc := dom.New()
		var problems []error
		ctx := oneui.New(doc, oneui.WithErrorHandler(func(err error) { problems = append(problems, err) }))
		box := built(ctx, "div")
		var heard []string
		var in oneui.NodeID
		var ls []oneui.Listener
		ctx.Batch(func() {
			in = ctx.CreateElement("input")
			ctx.Insert(box.Node(), in, oneui.Append)
			for _, typ := range []string{"blur", "focusout"} {
				ls = append(ls, ctx.AddListener(in, typ, func(e *oneui.Event) { heard = append(heard, e.Type) }))
			}
		})
		ctx.Focus(in)
		ctx.Batch(func() {
			if removeFirst {
				for _, l := range ls {
					l.Remove()
				}
			}
			ctx.Remove(box.Node())
		})
		if !slices.Equal(heard, []string{"blur", "focusout"}) || len(problems) != 0 {
			t.Errorf("listeners removed first %v: heard %v, problems %v", removeFirst, heard, problems)
		}
	}
}

// A blur listener that is removed from a node that stays is removed.
func TestRemovedBlurListenerStaysRemoved(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc)
	in := built(ctx, "input")
	calls := 0
	l := ctx.AddListener(in.Node(), "blur", func(*oneui.Event) { calls++ })
	ctx.Focus(in.Node())
	l.Remove()
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if doc.Node(in.Node()).Listens("blur") {
		t.Error("the document still listens")
	}
	doc.Blur("input")
	if calls != 0 {
		t.Error("a removed handler ran")
	}
}

// A host that knows only mice sends pointer events with no pointer fields.
func TestPlainPointerEventIsTheMouses(t *testing.T) {
	ctx := oneui.New(dom.New())
	el := built(ctx, "div")
	var got oneui.Event
	ctx.AddListener(el.Node(), "pointerdown", func(e *oneui.Event) { got = *e })
	ctx.Dispatch(el.Node(), &changeset.Event{Type: "pointerdown", Buttons: 1})
	if got.PointerType != "mouse" || got.PointerID != 1 || !got.IsPrimary || got.Pressure != 0.5 || got.Width != 1 {
		t.Errorf("%+v", got)
	}
}

package hello_test

import (
	"fmt"
	"os"

	hello "recursiveai.org/go/oneui/examples/hello"
)

func ExampleRender() {
	if err := hello.Render(os.Stdout); err != nil {
		fmt.Println(err)
	}
	// Output: <button>Clicked 1 times</button>
}

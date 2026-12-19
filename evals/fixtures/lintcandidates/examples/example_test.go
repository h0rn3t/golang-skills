package examples_test

import (
	"fmt"

	"example.com/lintcandidates/examples"
)

func ExampleGreet() {
	fmt.Println(examples.Greet("ada"))
}

func ExampleGreet_checked() {
	fmt.Println(examples.Greet("bob"))
	// Output: hello, bob
}

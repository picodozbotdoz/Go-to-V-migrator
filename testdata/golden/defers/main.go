package main

import "fmt"

func work(name string) (out string) {
	defer fmt.Println("leaving", name)
	fmt.Println("entering", name)
	defer func() {
		fmt.Println("cleanup for", name)
	}()
	return "done:" + name
}

func loopDefers() {
	for i := 0; i < 3; i++ {
		defer fmt.Println("deferred", i)
	}
	fmt.Println("loop body done")
}

func counter() int {
	x := 1
	defer fmt.Println("x at defer time:", x)
	x = 42
	return x
}

func main() {
	fmt.Println(work("a"))
	loopDefers()
	fmt.Println(counter())
}

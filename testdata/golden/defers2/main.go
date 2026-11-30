package main

import "fmt"

func trace(name string) func() {
	fmt.Println("enter", name)
	return func() { fmt.Println("leave", name) }
}

func work(n int) {
	defer trace(fmt.Sprintf("work%d", n))()
	fmt.Println("working", n)
	if n > 0 {
		defer trace("inner")()
	}
	fmt.Println("done", n)
}

func main() {
	work(0)
	work(1)
}

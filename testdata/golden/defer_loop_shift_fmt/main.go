// defer of a closure with a loop (V rejects break in defer), int shifts >= 32,
// %3d on unsigned, terminating nested switch.
package main

import "fmt"

func drain(flow chan int) (n int) {
	defer func() {
		for v := range flow {
			n += v
		}
	}()
	flow <- 1
	flow <- 2
	close(flow)
	return 0
}

func abs(x int) int {
	m := x >> 63
	return (x ^ m) - m
}

func kind(a, b int) string {
	switch a {
	case 0:
		switch b {
		case 1:
			return "zero-one"
		default:
			return "zero-other"
		}
	case 1:
		return "one"
	default:
		return "other"
	}
}

func main() {
	fmt.Println(drain(make(chan int, 2)))
	fmt.Println(abs(-5), abs(7))
	fmt.Println(kind(0, 1), kind(0, 2), kind(1, 0), kind(3, 3))
	var u uint32 = 7
	var w uint8 = 3
	fmt.Printf("%3d|%-4d|%03d\n", u, w, u)
}

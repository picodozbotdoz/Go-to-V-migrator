package main

import "fmt"

type group struct {
	name  string
	class []int
}

var digits = []int{0, 9}

var groups = map[string]group{
	"d": {name: "digit", class: digits},
}

func classify(xs []int) []string {
	var out []string
	for _, x := range xs {
	Switch:
		switch {
		case x < 0:
			out = append(out, "neg")
			continue
		case x%2 == 0:
			for i := 0; i < 3; i++ {
				if i == x {
					out = append(out, fmt.Sprint("small-even-", i))
					break Switch
				}
			}
			out = append(out, "even")
		default:
			if x > 100 {
				break Switch
			}
			out = append(out, "odd")
		}
		out = append(out, ".")
	}
	return out
}

func main() {
	fmt.Println(classify([]int{-1, 2, 4, 7, 101}))
	ch := make(chan int, 1)
	ch <- 5
Sel:
	select {
	case v := <-ch:
		if v > 1 {
			break Sel
		}
		fmt.Println("not reached")
	}
	fmt.Println("after select", groups["d"].name, groups["d"].class)
}

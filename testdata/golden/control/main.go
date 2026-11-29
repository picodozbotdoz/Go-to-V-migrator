package main

import "fmt"

func classify(n int) string {
	if n < 0 {
		return "negative"
	} else if n == 0 {
		return "zero"
	} else if n%2 == 0 {
		return "even"
	}
	return "odd"
}

func grade(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	default:
		return "C"
	}
}

func day(d int) string {
	switch d {
	case 0, 6:
		return "weekend"
	case 1, 2, 3, 4, 5:
		return "weekday"
	}
	return "?"
}

func main() {
	for _, n := range []int{-3, 0, 4, 7} {
		fmt.Println(n, classify(n))
	}
	fmt.Println(grade(95), grade(85), grade(10), day(0), day(3), day(9))
	sum := 0
	for i := 1; i <= 10; i++ {
		if i%3 == 0 {
			continue
		}
		sum += i
	}
	fmt.Println("sum", sum)
	n := 0
	for n < 5 {
		n++
	}
	k := 0
	for {
		k += 7
		if k > 30 {
			break
		}
	}
	fmt.Println(n, k)
outer:
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if j == 2 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			fmt.Println("pair", i, j)
		}
	}
	for i := range 3 {
		fmt.Print(i, " ")
	}
	fmt.Println()
	if x := n * 2; x > 5 {
		fmt.Println("x big", x)
	} else {
		fmt.Println("x small", x)
	}
	switch v := k % 4; v {
	case 1:
		fmt.Println("one")
		fallthrough
	case 2:
		fmt.Println("two-ish")
	default:
		fmt.Println("other", v)
	}
	for i, j := 0, 10; i < j; i, j = i+1, j-2 {
		fmt.Println("ij", i, j)
	}
}

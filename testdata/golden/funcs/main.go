package main

import "fmt"

func divmod(a, b int) (int, int) {
	return a / b, a % b
}

func swap(a, b string) (string, string) { return b, a }

func named(n int) (sq int, cube int) {
	sq = n * n
	cube = sq * n
	return
}

func sum(nums ...int) int {
	total := 0
	for _, n := range nums {
		total += n
	}
	return total
}

func apply(f func(int) int, xs []int) []int {
	out := make([]int, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func countdown(n int) {
	for n > 0 {
		fmt.Print(n, " ")
		n--
	}
	fmt.Println("liftoff")
}

func main() {
	q, r := divmod(17, 5)
	fmt.Println(q, r)
	a, b := swap("x", "y")
	fmt.Println(a, b)
	s, c := named(3)
	fmt.Println(s, c)
	fmt.Println(sum(), sum(1, 2, 3), sum([]int{4, 5}...))
	double := func(x int) int { return x * 2 }
	fmt.Println(apply(double, []int{1, 2, 3}))
	offset := 100
	fmt.Println(apply(func(x int) int { return x + offset }, []int{1, 2}))
	fmt.Println(fib(15))
	countdown(3)
	var fs []func() int
	for i := 0; i < 3; i++ {
		fs = append(fs, func() int { return i * i })
	}
	for _, f := range fs {
		fmt.Print(f(), " ")
	}
	fmt.Println()
}

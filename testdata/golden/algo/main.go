package main

import "fmt"

func bubble(a []int) {
	n := len(a)
	for i := 0; i < n; i++ {
		for j := 0; j < n-1-i; j++ {
			if a[j] > a[j+1] {
				a[j], a[j+1] = a[j+1], a[j]
			}
		}
	}
}

func quicksort(a []int) []int {
	if len(a) < 2 {
		return a
	}
	pivot := a[0]
	var less, more []int
	for _, x := range a[1:] {
		if x < pivot {
			less = append(less, x)
		} else {
			more = append(more, x)
		}
	}
	out := append(quicksort(less), pivot)
	return append(out, quicksort(more)...)
}

func binarySearch(a []int, target int) int {
	lo, hi := 0, len(a)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		switch {
		case a[mid] == target:
			return mid
		case a[mid] < target:
			lo = mid + 1
		default:
			hi = mid - 1
		}
	}
	return -1
}

type Matrix [][]int

func identity(n int) Matrix {
	m := make(Matrix, n)
	for i := range m {
		m[i] = make([]int, n)
		m[i][i] = 1
	}
	return m
}

func (m Matrix) Mul(o Matrix) Matrix {
	n := len(m)
	r := make(Matrix, n)
	for i := 0; i < n; i++ {
		r[i] = make([]int, n)
		for j := 0; j < n; j++ {
			for k := 0; k < n; k++ {
				r[i][j] += m[i][k] * o[k][j]
			}
		}
	}
	return r
}

func primes(n int) []int {
	sieve := make([]bool, n+1)
	var out []int
	for i := 2; i <= n; i++ {
		if !sieve[i] {
			out = append(out, i)
			for j := i * i; j <= n; j += i {
				sieve[j] = true
			}
		}
	}
	return out
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func memoFib() func(int) int {
	memo := map[int]int{}
	var fib func(int) int
	fib = func(n int) int {
		if n < 2 {
			return n
		}
		if v, ok := memo[n]; ok {
			return v
		}
		v := fib(n-1) + fib(n-2)
		memo[n] = v
		return v
	}
	return fib
}

func main() {
	a := []int{5, 2, 9, 1, 5, 6}
	bubble(a)
	fmt.Println(a)
	fmt.Println(quicksort([]int{3, 6, 1, 8, 2, 9, 4}))
	fmt.Println(binarySearch(a, 6), binarySearch(a, 7))
	m := Matrix{{1, 2}, {3, 4}}
	fmt.Println(m.Mul(m), m.Mul(identity(2)))
	fmt.Println(primes(50))
	fmt.Println(gcd(48, 18), gcd(17, 5))
	var x uint8 = 250
	x += 10
	fmt.Println(x, 7/2, -7/2, 7%3, -7%3, 1<<10, 0xff&0x0f, 6|1, 6^3, 100>>2)
	var flags uint32 = 0b1010
	flags &^= 0b0010
	fmt.Println(flags)
	f := memoFib()
	fmt.Println(f(40))
	var i64 int64 = 1 << 40
	fmt.Println(i64*2, float64(i64)/3)
}

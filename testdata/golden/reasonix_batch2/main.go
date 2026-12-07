// reasonix_batch2: constructs met transpiling DeepSeek-Reasonix (batch 2).
package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type Iter func() int

func (it Iter) Take(n int) []int {
	var out []int
	for i := 0; i < n; i++ {
		out = append(out, it())
	}
	return out
}

func takeThree(it Iter) []int { return it.Take(3) }

type MyErr struct{ Code int }

func (e MyErr) Error() string { return fmt.Sprint("code ", e.Code) }

type PErr struct{ Msg string }

func (e *PErr) Error() string { return e.Msg }

func asInto(err error, target *MyErr) bool { return errors.As(err, target) }

type Pt struct{ X, Y int }

type Nodes []*Pt

type Holder struct{ Kids Nodes }

func bump(p *Pt) Pt {
	cp := *p
	cp.X += 100
	p.Y++
	return cp
}

func two() (int, string) { return 7, "seven" }

func isVowelish(r rune) bool {
	return r == 'a' || r == 'e' || r == 'i' || r == 'o' || r == 'u' || r == 'y' ||
		r == 'A' || r == 'E' || r == 'I' || r == 'O' || r == 'U' || r == 'Y' ||
		r == '1' || r == '2' || r == '3' || r == '4' || r == '5' || r == '6' ||
		r == '7' || r == '8' || r == '9' || r == '0' || r == '!' || r == '?' ||
		r == '#' || r == '$' || r == '%' || r == '&' || r == '*' || r == '+' ||
		r == '-' || r == '=' || r == '@' || r == '^' || r == '~' || r == '|'
}

func gcdLoop(a, b int) int {
again:
	if b == 0 {
		return a
	}
	a, b = b, a%b
	goto again
}

func Max[T int | float64](a, b T) T { return max(a, b) }

func main() {
	n := 0
	fmt.Println(takeThree(func() int { n++; return n * n }))

	m := map[bool]string{true: "yes", false: "no"}
	m[n > 2] = "big"
	fmt.Println(len(m), m[true], m[false])

	xs := sort.StringSlice{"b", "c", "a"}
	sort.Sort(sort.Reverse(xs))
	fmt.Println(xs, sort.IsSorted(sort.IntSlice{1, 2, 3}), sort.SliceIsSorted([]int{3, 1}, func(i, j int) bool { return i < j }))
	fmt.Println(strings.SplitAfterN("a,b,c,d", ",", 3), len(strings.SplitAfterN("a,b", ",", -1)))

	const scale = 3
	f := func(v int) int {
		switch v {
		case scale:
			return v * scale
		}
		return v
	}
	fmt.Println(f(3), f(4))

	fmt.Println(isVowelish('e'), isVowelish('z'), isVowelish('|'))
	fmt.Println(gcdLoop(48, 18))

	pts := []Pt{{1, 2}, {3, 4}}
	i := 0
	for pts[i] != (Pt{3, 4}) {
		i++
	}
	fmt.Println("found at", i)

	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	close(ch)
	sum := 0
	func() {
		defer func() {
			for v := range ch {
				sum += v
			}
		}()
	}()
	fmt.Println("sum", sum)

	var me MyErr
	err := fmt.Errorf("wrap: %w", MyErr{Code: 42})
	fmt.Println(asInto(err, &me), me.Code)
	perr := fmt.Errorf("w: %w", &PErr{"p"})
	fmt.Println(errors.As(perr, new(*PErr)), errors.As(err, new(*PErr)))

	p := &Pt{1, 1}
	c := bump(p)
	fmt.Println(c, *p)

	var k int
	var s string
	kp := &k
	*kp, s = two()
	fmt.Println(k, s)

	fmt.Println(Max(3, 9), Max(2.5, 1.5))

	fns := make(chan func() int, 1)
	fns <- func() int { return 5 }
	fmt.Println((<-fns)())

	h := Holder{Kids: []*Pt{p}}
	fmt.Println(len(h.Kids), h.Kids[0].X)
}

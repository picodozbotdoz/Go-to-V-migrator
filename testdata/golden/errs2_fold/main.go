package main

import (
	"errors"
	"fmt"
)

var ErrBad = errors.New("bad input")

// hand-rolled parser so error text is fully under our control
func parse1(s string) (int, error) {
	if s == "" {
		return 0, ErrBad
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("parse %q: bad digit %q", s, string(r))
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

// error body continues (fold inside a loop)
func sumGood(items []string) int {
	total := 0
	for _, it := range items {
		n, err := parse1(it)
		if err != nil {
			continue
		}
		total += n
	}
	return total
}

// error body returns (fold inside a loop)
func firstBad(items []string) int {
	for i, it := range items {
		n, err := parse1(it)
		if err != nil {
			fmt.Println("bad at", i, ":", err)
			return -i - 1
		}
		_ = n
	}
	return -1
}

// labeled break in the error body
func firstBadLabeled(items []string) string {
	found := ""
loop:
	for _, it := range items {
		n, err := parse1(it)
		if err != nil {
			found = it
			break loop
		}
		_ = n
	}
	return found
}

// non-terminating error body: no fold, real err var in a loop
func countBad(items []string) int {
	bad := 0
	for _, it := range items {
		_, err := parse1(it)
		if err != nil {
			bad++
			fmt.Println("counted:", err)
		}
	}
	return bad
}

// fold inside switch cases
func tryKind(kind, s string) (string, error) {
	switch kind {
	case "num":
		n, err := parse1(s)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("num %d", n), nil
	case "len":
		if len(s) == 0 {
			return "", ErrBad
		}
		return fmt.Sprintf("len %d", len(s)), nil
	default:
		return "unknown", nil
	}
}

// sequential fallible calls
func compose(a, b string) (int, error) {
	x, err := parse1(a)
	if err != nil {
		return 0, err
	}
	y, err := parse1(b)
	if err != nil {
		return 0, fmt.Errorf("second: %v", err)
	}
	return x + y, nil
}

// err shadowing: inner if-init folds vs outer real err var
func shadow(s string) string {
	err := errors.New("outer")
	if _, err := parse1("no!"); err != nil {
		fmt.Println("inner:", err)
	}
	if v, err := parse1(s); err != nil {
		fmt.Println("ifinit bad:", err)
	} else {
		fmt.Println("ifinit ok:", v)
	}
	return err.Error()
}

// fold where the error body prints err with %v then returns
func directFold(s string) int {
	v, err := parse1(s)
	if err != nil {
		fmt.Println("direct fold:", err)
		return -1
	}
	return v
}

// error body references the value var v: must NOT fold (V or{} has no v yet)
func bodyUsesV(s string) int {
	v, err := parse1(s)
	if err != nil {
		fmt.Println("uses v:", v)
		return -1
	}
	return v
}

// fold inside a closure
func makeChecker(limit int) func(string) error {
	return func(s string) error {
		n, err := parse1(s)
		if err != nil {
			return fmt.Errorf("closure: %v", err)
		}
		if n > limit {
			return ErrBad
		}
		return nil
	}
}

// local error var captured across a closure boundary
func captureOuter(s string) string {
	var outer error
	inner := func() error {
		_, e2 := parse1(s)
		return e2
	}
	outer = inner()
	if outer != nil {
		return "caught: " + outer.Error()
	}
	return "clean"
}

func main() {
	fmt.Println(sumGood([]string{"1", "x", "3"}))
	fmt.Println(firstBad([]string{"5", "x", "3"}))
	fmt.Println(firstBadLabeled([]string{"5", "!", "3"}))
	fmt.Println(countBad([]string{"1", "x", "y", "4"}))
	a, err := tryKind("num", "7")
	fmt.Println(a, err)
	b, err := tryKind("num", "z")
	fmt.Println(b, err)
	c, err := tryKind("len", "hi")
	fmt.Println(c, err)
	d, err := tryKind("len", "")
	fmt.Println(d, err)
	e, err := tryKind("other", "q")
	fmt.Println(e, err)
	n, err := compose("2", "3")
	fmt.Println(n, err)
	n, err = compose("2", "z")
	fmt.Println(n, err)
	fmt.Println(shadow("9"))
	fmt.Println(directFold("12"))
	fmt.Println(bodyUsesV("nope"))
	chk := makeChecker(50)
	fmt.Println(chk("42"), chk("51"), chk("bad"))
	fmt.Println(captureOuter("8"), captureOuter("8z"))
}

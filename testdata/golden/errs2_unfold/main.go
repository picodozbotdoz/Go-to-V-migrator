// Covered: result calls in plain statement position - two-value
// assignments that the error-pattern machinery cannot fold into an
// if/binding, so they must still lower to V or-blocks, never to an
// invalid V tuple assignment.
package main

import (
	"errors"
	"fmt"
	"strconv"
)

func maybe(ok bool) (string, error) {
	if ok {
		return "yes", nil
	}
	return "", errors.New("nope")
}

func main() {
	// unfolded := form: err is used long after the call, no if follows
	s, err := strconv.Atoi("41")
	fmt.Println(s, err == nil)
	s, err = strconv.Atoi("x")
	fmt.Println(s, err != nil)
	// plain = form between calls
	n, err2 := maybe(true)
	fmt.Println(n, err2 == nil)
	m, err3 := maybe(false)
	fmt.Println(m, err3 != nil)
	// blank error target: partial value kept
	v, _ := strconv.Atoi("7")
	fmt.Println(v)
	// unfolded call inside a loop body
	for i := 0; i < 2; i++ {
		k, e := strconv.Atoi(fmt.Sprint(i * 11))
		fmt.Println(k, e == nil)
	}
}

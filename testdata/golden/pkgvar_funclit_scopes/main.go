// if-init scoped locals inside a func literal in a package var initializer.
package main

import (
	"fmt"
	"io"
	"os"
)

type fn func(w io.Writer, n int) error

func register(f fn) fn { return f }

var J = register(fn(func(w io.Writer, n int) error {
	if _, err := fmt.Fprintln(w, "["); err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		if i > 0 {
			if _, err := fmt.Fprintln(w, ","); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprint(w, "  x"); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, "]"); err != nil {
		return err
	}
	return nil
}))

func main() {
	fmt.Println(J(os.Stdout, 3))
}

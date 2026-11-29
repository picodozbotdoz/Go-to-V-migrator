package main

import (
	"errors"
	"fmt"
)

// Probes for fmt.Errorf with %w wrapping and errors flowing through fmt
// verbs (including inside `any` and slices). errors.Is/As are NOT mapped by
// the transpiler yet, so they are deliberately not exercised here.

type DenseErr struct {
	Code int
}

func (e *DenseErr) Error() string { return fmt.Sprintf("dense(%d)", e.Code) }

func main() {
	base := errors.New("disk full")
	fmt.Println(base)

	wrapped := fmt.Errorf("write failed: %w", base)
	fmt.Println(wrapped)
	fmt.Printf("%v | %s\n", wrapped, wrapped)

	double := fmt.Errorf("ctx: %w", wrapped)
	fmt.Println(double)

	// wrapping a custom error type
	de := &DenseErr{Code: 7}
	wde := fmt.Errorf("op: %w", de)
	fmt.Println(wde)

	// error verbs
	fmt.Printf("%q\n", base)
	fmt.Printf("[%.10s]\n", wrapped)

	// errors inside any
	var anyE any = wrapped
	fmt.Println(anyE)
	fmt.Printf("%s|%v\n", anyE, anyE)

	// errors inside a slice
	lst := []error{base, wrapped, de}
	fmt.Println(lst)

	// Errorf with several verbs and multiple %w
	fmt.Println(fmt.Errorf("%s: %w (%d)", "net", base, 3))

	// plain formatting (no %w) keeps working
	fmt.Println(fmt.Errorf("plain %v %d", "err", 5))
}

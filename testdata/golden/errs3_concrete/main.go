package main

import (
	"errors"
	"fmt"
)

type CodeErr struct {
	Code int
	What string
}

func (e CodeErr) Error() string { return fmt.Sprintf("code %d: %s", e.Code, e.What) }

type DeepErr struct{ Depth int }

func (e *DeepErr) Error() string { return fmt.Sprintf("deep %d", e.Depth) }

type Stat int

func (s Stat) Error() string { return "stat " + fmt.Sprint(int(s)) }

func take(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

func makeErr(code int) error {
	return CodeErr{code, "made"}
}

var gErr error = CodeErr{9, "global"}

func main() {
	// value-struct error into error-typed var
	var e error = CodeErr{3, "low"}
	fmt.Println("var:", e, e == nil)
	// pointer-struct error
	var p error = &DeepErr{5}
	fmt.Println("ptr:", p)
	// named-int error
	var s error = Stat(2)
	fmt.Println("stat:", s)
	// global decl
	fmt.Println("global:", gErr)
	// explicit conversion comparisons
	fmt.Println("eq:", e == error(CodeErr{3, "low"}), e == error(CodeErr{4, "low"}))
	fmt.Println("neq:", e != error(CodeErr{3, "low"}))
	// sentinel identity via error-typed var
	sent := e
	fmt.Println("identity:", e == sent)
	// into []error
	sl := []error{nil, CodeErr{1, "x"}, &DeepErr{2}, Stat(3)}
	for i, it := range sl {
		fmt.Println(i, it)
	}
	// passed to func(error)
	fmt.Println(take(CodeErr{7, "given"}))
	fmt.Println(take(nil))
	fmt.Println(take(Stat(4)))
	// returned as error
	r := makeErr(6)
	fmt.Println("ret:", r)
	// stored into struct field
	type box struct{ e error }
	b := box{Stat(8)}
	fmt.Println("field:", b.e)
	// reassignment through the interface var
	e = &DeepErr{1}
	fmt.Println("reassigned:", e)
	e = nil
	fmt.Println("cleared:", e == nil)
	// errors.New sentinel: same variable identity holds in Go and V
	sentinel := errors.New("sentinel")
	var ref error = sentinel
	fmt.Println("sentinel:", ref == sentinel, ref != nil)
}

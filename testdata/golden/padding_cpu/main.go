package main

import (
	"fmt"
	"strings"
)

type CPU uint64
type Feature uint64

func (cpu *CPU) set(f Feature, on bool) {
	if on {
		*cpu |= CPU(f)
	} else {
		*cpu &^= CPU(f)
	}
}

type S struct {
	_ [8]byte
	A int
	_ [8]byte
}

var X struct {
	_ [8]byte
	B bool
	_ [8]byte
}

func main() {
	var c CPU
	c.set(4, true)
	c.set(1, true)
	c.set(4, false)
	fmt.Println(c)
	for p := range strings.SplitSeq("a,b,,c", ",") {
		fmt.Println(p)
	}
	for p := range strings.FieldsSeq(" x  y ") {
		fmt.Println(p)
	}
	s := S{A: 3}
	X.B = true
	fmt.Println(s.A, X.B)
}

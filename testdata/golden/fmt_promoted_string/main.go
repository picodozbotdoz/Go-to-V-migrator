package main

import (
	"bytes"
	"errors"
	"fmt"
)

type state struct {
	bytes.Buffer
	level int
}

type name struct{ s string }

func (n *name) String() string { return "name:" + n.s }

type wrapsPtr struct {
	*name
	extra int
}

type wrapsIface struct {
	fmt.Stringer
}

type wrapsErr struct {
	error
	code int
}

func main() {
	st := &state{}
	st.WriteString("hello")
	fmt.Println(st)
	fmt.Printf("%v|%s\n", st, st)
	var a any = st
	fmt.Println(a)
	w := wrapsPtr{&name{"x"}, 1}
	fmt.Println(w, &w)
	a = w
	fmt.Printf("%v\n", a)
	wi := wrapsIface{&name{"y"}}
	fmt.Println(wi)
	we := wrapsErr{errors.New("boom"), 2}
	fmt.Println(we)
	a = we
	fmt.Println(a)
}

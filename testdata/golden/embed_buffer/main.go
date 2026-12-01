package main

import (
	"bytes"
	"fmt"
)

type encState struct {
	bytes.Buffer
	n int
}

func (e *encState) put(s string) {
	e.WriteString(s)
	e.WriteByte(',')
	e.n++
}

func main() {
	var e encState
	e.put("a")
	e.put("bc")
	fmt.Println(e.String(), e.Len(), e.n)
	b := e.Bytes()
	fmt.Println(string(b))
	e.Reset()
	fmt.Println(e.Len())
}

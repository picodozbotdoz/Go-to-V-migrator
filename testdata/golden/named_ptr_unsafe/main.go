// Named pointer type through unsafe.Pointer (otel telemetry Value.AsSlice).
package main

import (
	"fmt"
	"unsafe"
)

type Value struct{ n int }
type sliceptr *Value

type V struct {
	any any
	num int
}

func (v V) slice() []Value {
	return unsafe.Slice((*Value)(unsafe.Pointer(v.any.(sliceptr))), v.num)
}

func main() {
	vals := []Value{{1}, {2}}
	v := V{any: sliceptr(unsafe.SliceData(vals)), num: 2}
	fmt.Println(v.slice()[1].n)
}

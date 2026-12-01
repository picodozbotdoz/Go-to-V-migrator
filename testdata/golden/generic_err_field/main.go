// An `error` field in a generic struct instantiated from another package
// (V mis-generates its `none` default there).
package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/generic_err_field/stream"
)

type Ev struct{ N int }

type local[T any] struct {
	v   T
	err error
}

func main() {
	s := stream.New(Ev{3})
	fmt.Println(s.Err() == nil, s.Next(), s.Cur().N, s.Next())
	*s = stream.Stream[Ev]{}
	s.Fail("boom")
	fmt.Println(s.Err(), s.Next())
	l := local[int]{v: 1}
	fmt.Println(l.err == nil)
	l.err = fmt.Errorf("e%d", l.v)
	fmt.Println(l.err)
	l2 := local[string]{"x", nil}
	fmt.Println(l2.err == nil, l2.v)
}

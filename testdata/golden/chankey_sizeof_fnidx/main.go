// chan map keys (identity), sizeof of a composite literal, fns[i](x).
package main

import (
	"fmt"
	"unsafe"
)

type sub struct{ name string }

type hdr struct {
	a uint32
	b uint64
}

func inc(x int) int { return x + 1 }
func dbl(x int) int { return x * 2 }

var ops = [...]func(int) int{inc, dbl}

func main() {
	subs := map[chan []byte]sub{}
	a, b := make(chan []byte, 1), make(chan []byte, 1)
	subs[a] = sub{"a"}
	subs[b] = sub{"b"}
	n := 0
	for ch, s := range subs {
		if (<-chan []byte)(ch) != (<-chan []byte)(a) {
			continue
		}
		n++
		fmt.Println("found", s.name)
	}
	delete(subs, a)
	_, okA := subs[a]
	fmt.Println(n, len(subs), okA)
	fmt.Println(unsafe.Sizeof(hdr{}) >= 12)
	idx := [][]int{{1}}
	fmt.Println(ops[idx[0][0]](5), ops[0](5))
}

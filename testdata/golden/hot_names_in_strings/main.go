// String literals that spell go2v's generic helper calls must survive the
// helper-call rewriting untouched (the self-hosted transpiler keeps its
// tables of those names in string literals).
package main

import (
	"fmt"
	"strings"
)

var hot = []string{"go2v.unbox2[", "go2v.zero[", "go_reflect.load["}

func main() {
	src := "x := go2v.zero[int]() // go2v.cp[string](s)\n"
	for _, h := range hot {
		fmt.Println(h, strings.Contains(src, h))
	}
	fmt.Print(src)
	fmt.Println(`go2v.unref2[IError, E](x)`, 'g')
}

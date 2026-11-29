// Reads another package's mutable package-level variable (V: __global read
// through a pub accessor).
package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs_globals/counter"
)

func main() {
	fmt.Println(counter.Label, counter.Total)
	counter.Bump()
	counter.Bump()
	fmt.Println(counter.Label, counter.Total)
}

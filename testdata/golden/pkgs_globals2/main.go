// Writes another package's exported package variable: plain store,
// compound add and increment, plus reads in between.
package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs_globals2/counter"
)

func main() {
	fmt.Println(counter.Label, counter.Total)
	counter.Total = 42
	fmt.Println(counter.Total)
	counter.Bump()
	fmt.Println(counter.Total)
	counter.Total += 6
	fmt.Println(counter.Total)
	counter.Total--
	counter.Total -= 8
	fmt.Println(counter.Total)
	counter.Label = "changed"
	fmt.Println(counter.Label, counter.Total)
}

// Translates a program split over several local packages.
package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs/geo"
	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs/registry"
)

func main() {
	reg := registry.New()
	c := geo.NewCircle(2)
	reg.Add("box", geo.Rect{W: 2, H: 3})
	reg.Add("disk", c)
	c.Scale()
	for _, n := range reg.Names() {
		s, err := reg.Get(n)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(n, "->", geo.Describe(s))
	}
	if _, err := reg.Get("nope"); err != nil {
		fmt.Println("error:", err)
	}
	var none geo.Shape
	fmt.Println(geo.Describe(none))
	fmt.Println(reg.Total(0), reg.Total(geo.KindCircle), geo.KindRect, geo.Unit)
	fmt.Println("described", geo.Described())
}

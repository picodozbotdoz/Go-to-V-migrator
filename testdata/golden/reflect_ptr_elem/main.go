// reflect.TypeOf((*T)(nil)).Elem() inside a generic fn of another package,
// called from package init.
package main

import (
	"fmt"
	"math/big"
	"reflect"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/reflect_ptr_elem/reg"
)

type Union struct {
	A string
	B int
}

type Other struct{ X float64 }

func init() {
	reg.Register[Union]("union")
	reg.Register[Other]("other")
}

func main() {
	fmt.Println(reg.Name(Union{}), reg.Name(Other{}), reg.Name(3) == "")
	m := map[reflect.Type]int{reflect.TypeFor[big.Int](): 1, reflect.TypeOf((*big.Rat)(nil)).Elem(): 2}
	fmt.Println(m[reflect.TypeOf(big.Int{})], m[reflect.TypeOf(*big.NewRat(1, 2))], reflect.TypeFor[big.Int]().String())
}

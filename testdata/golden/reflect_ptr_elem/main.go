// reflect.TypeOf((*T)(nil)).Elem() inside a generic fn of another package,
// called from package init.
package main

import (
	"fmt"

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
}

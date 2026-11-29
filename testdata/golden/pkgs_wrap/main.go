// Exercises errors.Is and errors.As across a package boundary: the chain is
// built from wlib types and walked by the go_errors shim.
package main

import (
	"errors"
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs_wrap/wlib"
)

func main() {
	err := wlib.New("outer", wlib.New("inner", wlib.ErrBase))
	fmt.Println("is:", errors.Is(err, wlib.ErrBase))
	fmt.Println("is base fn:", errors.Is(err, wlib.Base()))
	fmt.Println("is miss:", errors.Is(err, errors.New("wlib-base")))
	var w *wlib.WrapErr
	fmt.Println("as:", errors.As(err, &w), w != nil, w.Msg)
	var w2 *wlib.WrapErr
	fmt.Println("as miss:", errors.As(wlib.ErrBase, &w2), w2 == nil)
	fmt.Println("msg:", err.Error())
	shallow := wlib.New("shallow", nil)
	fmt.Println("is shallow:", errors.Is(shallow, wlib.ErrBase), errors.Is(shallow, shallow))
}

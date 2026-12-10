package main

import (
	"fmt"
	"reflect"
)

func kindOf[K comparable](k K) reflect.Kind {
	var key K
	_ = k
	return reflect.TypeOf(key).Kind()
}

func main() {
	fmt.Println(kindOf("a"), kindOf(3), kindOf(int8(1)))
}

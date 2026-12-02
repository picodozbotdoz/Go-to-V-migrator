package main

import "fmt"

type Elt [4]byte
type Key [4]byte

func setOne(e *Elt) { e[0] = 1 }

func f(k *Key) {
	w := [3]Elt{}
	w[0] = *(*Elt)(k)
	setOne(&w[1])
	fmt.Println(w)
}

func main() { k := Key{9, 8, 7, 6}; f(&k) }

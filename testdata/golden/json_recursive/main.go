// json_recursive: encoders for generic, recursive and anonymous struct
// types are emitted once as helpers instead of being inlined per use.
package main

import (
	"encoding/json"
	"fmt"
)

type Tree[T any] struct {
	Val  T          `json:"val"`
	Kids []*Tree[T] `json:"kids,omitempty"`
}

type Pair struct {
	A struct {
		X int    `json:"x"`
		S string `json:"s"`
	} `json:"a"`
	B []struct {
		Y bool `json:"y"`
	} `json:"b"`
	Ints Tree[int]     `json:"ints"`
	Strs *Tree[string] `json:"strs"`
}

func main() {
	var p Pair
	p.A.X = 7
	p.A.S = "hi"
	p.B = append(p.B, struct {
		Y bool `json:"y"`
	}{true})
	p.Ints = Tree[int]{Val: 1, Kids: []*Tree[int]{{Val: 2}, {Val: 3, Kids: []*Tree[int]{{Val: 4}}}}}
	b, err := json.Marshal(p)
	fmt.Println(string(b), err)
	p.Strs = &Tree[string]{Val: "root"}
	b, err = json.Marshal(&p)
	fmt.Println(string(b), err)
	t := Tree[string]{Val: "x", Kids: []*Tree[string]{{Val: "y"}}}
	b, _ = json.Marshal(t)
	fmt.Println(string(b))
}

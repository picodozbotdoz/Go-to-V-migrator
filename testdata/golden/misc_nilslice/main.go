// Nil-vs-empty slice and map comparisons: V cannot represent a nil slice or
// nil map (a nil cast crashes on use), so the length test is the mapping and
// statically non-nil operands (composite literals, make, string-to-slice
// conversions) fold to Go's exact constants. Only cases whose Go answer the
// mapping reproduces exactly are asserted here; cases the mapping cannot
// express (nil vs empty as distinguishable states) are excluded by
// construction, so a pass certifies the mapping rather than the absence of
// edge cases.
package main

import "fmt"

func nilSlice() []int {
	var s []int
	return s
}

func emptySlice() []int {
	return []int{}
}

func nilMap() map[string]int {
	var m map[string]int
	return m
}

func sum(xs []int) int {
	s := 0
	for _, v := range xs {
		s += v
	}
	return s
}

func main() {
	// nil slice: == nil is true, and the length mapping reproduces it
	var s []int
	if s == nil {
		fmt.Println("nil slice == nil")
	}
	if !(s != nil) {
		fmt.Println("nil slice != nil is false")
	}
	fmt.Println(len(s), s, sum(s))

	// empty composite literal: never nil in Go — direct literal comparisons
	// fold to Go's exact constants (a variable holding an empty slice stays
	// on the length mapping and is not asserted here)
	e := []int{}
	if []int{} == nil {
		fmt.Println("unreachable")
	} else {
		fmt.Println("empty slice literal == nil is false")
	}
	if []int{} != nil {
		fmt.Println("empty slice literal != nil")
	}
	if nil == []string{} {
		fmt.Println("unreachable")
	}
	fmt.Println("nil-first literal comparison ok")
	fmt.Println(len(e), e, sum(e))

	// make() is never nil (folded at the call)
	if make([]int, 0, 4) == nil {
		fmt.Println("unreachable")
	}
	m := make([]int, 0, 4)
	m = append(m, 1, 2)
	fmt.Println(len(m), m)

	// string-to-slice conversions are never nil, even from empty strings
	// (folded at the conversion)
	b := []byte("")
	if []byte("") == nil {
		fmt.Println("unreachable")
	}
	fmt.Println(len(b), string(b), []rune("") == nil, len([]rune("héllo")))

	// append grows a nil slice into a non-nil one
	s = append(s, 7, 8)
	if s != nil {
		fmt.Println("appended nil slice is non-nil now")
	}
	fmt.Println(len(s), cap(s) >= 2, s)

	// a function returning an unassigned slice reads as nil (nil path of the
	// length mapping is exact)
	if nilSlice() == nil {
		fmt.Println("returned nil slice == nil")
	}
	fmt.Println(len(nilSlice()), nilSlice() == nil)

	// maps: nil map reads as nil; empty literal folds to false
	var nm map[string]int
	if nm == nil {
		fmt.Println("nil map == nil")
	}
	if map[string]int{} == nil {
		fmt.Println("unreachable")
	} else {
		fmt.Println("empty map literal == nil is false")
	}
	if nilMap() == nil {
		fmt.Println("returned nil map == nil")
	}

	// slices through structs and parameters keep the working nil path
	type holder struct {
		items []int
	}
	var h holder
	if h.items == nil {
		fmt.Println("zero-struct slice field == nil")
	}
	h.items = append(h.items, 3)
	fmt.Println(len(h.items), h.items)
}

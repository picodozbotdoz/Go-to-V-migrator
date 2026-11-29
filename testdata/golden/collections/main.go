package main

import (
	"fmt"
	"sort"
)

func modify(xs []int) {
	xs[0] = 100
}

func grow(m map[string]int, k string) {
	m[k]++
}

func main() {
	xs := []int{5, 3, 8}
	xs = append(xs, 1, 9)
	fmt.Println(xs, len(xs))
	modify(xs)
	fmt.Println(xs[0], xs[1:3], xs[:2], xs[3:])
	ys := make([]int, 3)
	n := copy(ys, xs)
	fmt.Println(n, ys)
	sort.Ints(xs)
	fmt.Println(xs)
	var empty []string
	fmt.Println(len(empty), empty == nil)
	empty = append(empty, "a")
	fmt.Println(empty)
	grid := [][]int{{1, 2}, {3, 4}}
	grid[1][0] = 30
	fmt.Println(grid, grid[1])
	arr := [4]int{1, 2}
	arr[3] = 7
	fmt.Println(arr, len(arr))
	m := map[string]int{"a": 1, "b": 2}
	m["c"] = 3
	grow(m, "a")
	delete(m, "b")
	fmt.Println(m, len(m))
	v, ok := m["a"]
	fmt.Println(v, ok)
	_, ok = m["zz"]
	fmt.Println(ok, m["missing"])
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println(keys)
	people := []struct {
		Name string
		Age  int
	}{{"bob", 30}, {"al", 25}, {"cy", 35}}
	sort.Slice(people, func(i, j int) bool { return people[i].Age < people[j].Age })
	for i, p := range people {
		fmt.Println(i, p.Name, p.Age)
	}
	counts := map[rune]int{}
	for _, r := range "hello" {
		counts[r]++
	}
	fmt.Println(counts['l'], counts['h'])
	nested := map[string][]int{}
	nested["x"] = append(nested["x"], 1, 2)
	fmt.Println(nested)
	total := 0
	for _, row := range grid {
		for _, c := range row {
			total += c
		}
	}
	fmt.Println(total)
}

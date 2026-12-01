package main

import "fmt"

type featureSet[T any] struct {
	uniqueID func(T) string
	items    []T
}

func paginate[T any](fs *featureSet[T]) []string {
	var out []string
	fs.items = append(fs.items, fs.items[0])
	for _, it := range fs.items {
		out = append(out, fs.uniqueID(it))
	}
	return out
}

func main() {
	a := &featureSet[int]{uniqueID: func(i int) string { return fmt.Sprint("i", i) }, items: []int{1, 2}}
	b := &featureSet[string]{uniqueID: func(s string) string { return "s" + s }, items: []string{"x"}}
	fmt.Println(paginate(a), paginate(b))
}

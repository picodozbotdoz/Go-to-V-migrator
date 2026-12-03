package main

import "fmt"

type Array interface {
	[0]any | [1]any | [2]any | [3]any | [4]any
}

type Row[D Array] interface{ Values() D }

type row struct{ a, b int }

func (r row) Values() [2]any { return [2]any{r.a, r.b} }

type Builder[I Row[D], S Array, D Array] struct{ n int }

func NewBuilder[I Row[D], S Array, D Array]() *Builder[I, S, D] {
	var d D
	var s S
	return &Builder[I, S, D]{n: len(d) + len(s)}
}

func (b *Builder[I, S, D]) Build(static S, items []I) []any {
	var vals D
	var out []any
	for i := 0; i < len(static); i++ {
		out = append(out, static[i])
	}
	for _, it := range items {
		vals = it.Values()
		for i := 0; i < len(vals); i++ {
			out = append(out, vals[i])
		}
	}
	fmt.Println("dyn len", len(vals))
	return out
}

func sum(xs []any) int { return len(xs) }

func main() {
	var a [1]any
	var c [2]any
	fmt.Println(sum(a[:]), sum(c[:]))
	b := NewBuilder[row, [1]any, [2]any]()
	fmt.Println("total", b.n)
	fmt.Println(b.Build([1]any{"x"}, []row{{1, 2}, {3, 4}}))
}

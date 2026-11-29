package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type Number interface {
	~int | ~int64 | ~float64
}

type Celsius float64

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func Map[T, U any](xs []T, f func(T) U) []U {
	out := make([]U, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func Filter[T any](xs []T, keep func(T) bool) []T {
	var out []T
	for _, x := range xs {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

func Reduce[T, A any](xs []T, init A, f func(A, T) A) A {
	acc := init
	for _, x := range xs {
		acc = f(acc, x)
	}
	return acc
}

func MaxOf[T cmp.Ordered](a T, rest ...T) T {
	m := a
	for _, r := range rest {
		if r > m {
			m = r
		}
	}
	return m
}

type Stack[T any] struct {
	items []T
}

func (s *Stack[T]) Push(v T) { s.items = append(s.items, v) }

func (s *Stack[T]) Pop() (T, bool) {
	var zero T
	if len(s.items) == 0 {
		return zero, false
	}
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v, true
}

func (s *Stack[T]) Len() int { return len(s.items) }

type Pair[K comparable, V any] struct {
	Key K
	Val V
}

func (p Pair[K, V]) String() string { return fmt.Sprintf("%v=%v", p.Key, p.Val) }

func SortedPairs[K cmp.Ordered, V any](m map[K]V) []Pair[K, V] {
	out := make([]Pair[K, V], 0, len(m))
	for k, v := range m {
		out = append(out, Pair[K, V]{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

type Cache[K comparable, V any] struct {
	data  map[K]V
	order []K
	limit int
}

func NewCache[K comparable, V any](limit int) *Cache[K, V] {
	return &Cache[K, V]{data: make(map[K]V), limit: limit}
}

func (c *Cache[K, V]) Put(k K, v V) {
	if _, ok := c.data[k]; !ok {
		c.order = append(c.order, k)
	}
	c.data[k] = v
	for len(c.order) > c.limit {
		old := c.order[0]
		c.order = c.order[1:]
		delete(c.data, old)
	}
}

func (c *Cache[K, V]) Get(k K) (V, bool) {
	v, ok := c.data[k]
	return v, ok
}

// ---- embedding ----

type Logger interface {
	Log(msg string)
}

type Named interface {
	Name() string
}

type NamedLogger interface {
	Logger
	Named
}

type baseLogger struct {
	prefix string
	lines  []string
}

func (b *baseLogger) Log(msg string) { b.lines = append(b.lines, b.prefix+msg) }

type Service struct {
	*baseLogger
	name string
}

func (s *Service) Name() string { return s.name }

type Animal struct{ sound string }

func (a Animal) Speak() string { return a.sound }
func (a Animal) Kind() string  { return "animal" }

type Dog struct {
	Animal
	tricks int
}

func (d Dog) Kind() string { return "dog" }

type Puppy struct {
	Dog
	age int
}

// ---- closures ----

func counter() (func() int, func()) {
	n := 0
	return func() int { n++; return n }, func() { n = 0 }
}

type Handler func(string) (string, error)

func chain(hs ...Handler) Handler {
	return func(s string) (string, error) {
		for _, h := range hs {
			var err error
			s, err = h(s)
			if err != nil {
				return "", err
			}
		}
		return s, nil
	}
}

type Op struct {
	name string
	fn   func(int, int) int
}

func main() {
	fmt.Println(Sum([]int{1, 2, 3}), Sum([]float64{1.5, 2.25}), Sum([]Celsius{10, 20.5}))
	strs := Map([]int{1, 2, 3}, func(i int) string { return strings.Repeat("*", i) })
	fmt.Println(strs, len(strs))
	evens := Filter([]int{1, 2, 3, 4, 5, 6}, func(i int) bool { return i%2 == 0 })
	fmt.Println(evens)
	total := Reduce(evens, "", func(a string, i int) string { return a + fmt.Sprint(i) })
	fmt.Println(total, MaxOf(3, 9, 2), MaxOf("b", "a", "c"), MaxOf(1.5))

	var st Stack[string]
	st.Push("a")
	st.Push("b")
	v, ok := st.Pop()
	fmt.Println(v, ok, st.Len())
	st.Pop()
	_, ok = st.Pop()
	fmt.Println(ok)

	ps := SortedPairs(map[string]int{"z": 26, "a": 1, "m": 13})
	fmt.Println(ps, ps[0].String())

	c := NewCache[string, []int](2)
	c.Put("x", []int{1})
	c.Put("y", []int{2})
	c.Put("z", []int{3})
	_, hasX := c.Get("x")
	zv, hasZ := c.Get("z")
	fmt.Println(hasX, hasZ, zv, len(c.data))

	fmt.Println(slices.Contains(strs, "**"), slices.Index(strs, "***"), slices.Max([]int{4, 8, 1}))
	sorted := slices.Clone(evens)
	slices.SortFunc(sorted, func(a, b int) int { return cmp.Compare(b, a) })
	fmt.Println(sorted, evens)

	svc := &Service{baseLogger: &baseLogger{prefix: "[svc] "}, name: "agent"}
	var nl NamedLogger = svc
	nl.Log("started")
	nl.Log("ready " + nl.Name())
	fmt.Println(svc.lines)

	p := Puppy{Dog: Dog{Animal: Animal{sound: "yip"}, tricks: 2}, age: 1}
	fmt.Println(p.Speak(), p.Kind(), p.Dog.Animal.Kind(), p.tricks, p.sound)

	next, reset := counter()
	next()
	next()
	fmt.Println(next())
	reset()
	fmt.Println(next())

	var funcs []func() int
	for i := 0; i < 3; i++ {
		funcs = append(funcs, func() int { return i * i })
	}
	for _, f := range funcs {
		fmt.Print(f(), " ")
	}
	fmt.Println()

	upper := func(s string) (string, error) { return strings.ToUpper(s), nil }
	trim := func(s string) (string, error) { return strings.TrimSpace(s), nil }
	fail := func(s string) (string, error) {
		if s == "" {
			return "", errors.New("empty")
		}
		return s + "!", nil
	}
	h := chain(trim, upper, fail)
	out, err := h("  hello ")
	fmt.Println(out, err)
	_, err = h("   ")
	fmt.Println(err)

	ops := []Op{{"add", func(a, b int) int { return a + b }}, {"mul", func(a, b int) int { return a * b }}}
	for _, op := range ops {
		fmt.Println(op.name, op.fn(6, 7))
	}

	var fib func(int) int
	fib = func(n int) int {
		if n < 2 {
			return n
		}
		return fib(n-1) + fib(n-2)
	}
	fmt.Println(fib(15))

	logf := svc.Log
	logf("via method value")
	fmt.Println(len(svc.lines), svc.lines[2])
}

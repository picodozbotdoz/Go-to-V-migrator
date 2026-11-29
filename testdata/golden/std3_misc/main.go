package main

import (
	"crypto/subtle"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// LevelFormat mirrors zerolog's reassignable hook vars.
var LevelFormat = func(l int) string { return fmt.Sprintf("L%d", l) }

type store struct{ data map[string]int }

type sink struct{ out *strings.Builder }

func (s *sink) write(w *strings.Builder, msg string) {
	w.WriteString("[" + msg + "]")
}

func register(f func(*strings.Builder, string), w *strings.Builder) {
	f(w, "via method value")
}

// cb has an unnamed pointer parameter after the first one.
type cb func(map[string]int, *strings.Builder) error

func main() {
	fmt.Println(LevelFormat(3))
	LevelFormat = func(l int) string { return strings.Repeat("*", l) }
	fmt.Println(LevelFormat(3))

	s := store{data: map[string]int{"a": 1, "b": 2}}
	cp := map[string]int{"z": 26}
	maps.Copy(cp, s.data)
	fmt.Println(len(cp), cp["a"], cp["z"], slices.Sorted(maps.Keys(cp)))
	cl := maps.Clone(cp)
	cl["q"] = 1
	fmt.Println(len(cp), len(cl))

	var sb strings.Builder
	k := &sink{}
	register(k.write, &sb)
	fmt.Println(sb.String())

	var f cb = func(m map[string]int, b *strings.Builder) error {
		b.WriteString(fmt.Sprint(len(m)))
		return nil
	}
	var sb2 strings.Builder
	err := f(cp, &sb2)
	fmt.Println(err, sb2.String())

	fmt.Println(subtle.ConstantTimeCompare([]byte("tok"), []byte("tok")), subtle.ConstantTimeCompare([]byte("a"), []byte("b")))
}

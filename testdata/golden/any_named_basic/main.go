// any_named_basic: named basic types (time.Duration, local ones) keep
// their identity inside any: type switches, %T, %v and == tell them apart
// from their underlying type.
package main

import (
	"fmt"
	"time"
)

type Celsius float64

func (c Celsius) String() string { return fmt.Sprintf("%.1fC", float64(c)) }

type ID int64

func kind(v any) string {
	switch x := v.(type) {
	case time.Duration:
		return "duration " + x.String()
	case ID:
		return fmt.Sprintf("id %d", int64(x))
	case int64:
		return fmt.Sprintf("int64 %d", x)
	case Celsius:
		return "celsius " + x.String()
	case float64:
		return fmt.Sprint("float ", x)
	case fmt.Stringer:
		return "stringer " + x.String()
	}
	return "other"
}

// kindRev lists the underlying type first: int64 must not catch Durations.
func kindRev(v any) string {
	switch v.(type) {
	case int64:
		return "int64"
	case float64:
		return "float64"
	case time.Duration:
		return "duration"
	case ID:
		return "id"
	case Celsius:
		return "celsius"
	}
	return "other"
}

func main() {
	vals := []any{time.Second * 3, ID(7), int64(9), Celsius(21.5), 2.5}
	for _, v := range vals {
		fmt.Println(kind(v))
	}
	fmt.Println(vals...)
	for _, v := range vals {
		fmt.Print(kindRev(v), " ")
	}
	fmt.Println()
	fmt.Print(vals...)
	fmt.Println()
	fmt.Println(fmt.Sprint("a", 1, 2, "b", "c", time.Hour), fmt.Sprintln(vals...))
	fmt.Printf("%T %T %v %s\n", vals[3], vals[0], vals[3], vals[0])
	fmt.Printf("%v %d %T %T\n", vals[0], vals[1], vals[1], vals[2])
	var s fmt.Stringer = Celsius(3)
	fmt.Println(s, s.String())
	if d, ok := vals[0].(time.Duration); ok {
		fmt.Println("ok", d)
	}
	if _, ok := vals[2].(time.Duration); !ok {
		fmt.Println("int64 is not a Duration")
	}
	m := map[string]any{"t": time.Minute, "n": int64(60)}
	fmt.Println(m["t"], m["n"], m["t"] == time.Minute, m["n"] == time.Minute)
}

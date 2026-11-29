package main

import "fmt"

type Color int

const (
	Red Color = iota
	Green
	Blue
)

func (c Color) String() string {
	switch c {
	case Red:
		return "Red"
	case Green:
		return "Green"
	}
	return fmt.Sprintf("Color(%d)", int(c))
}

type Weekday int

const (
	_  = iota
	KB = 1 << (10 * iota)
	MB
	GB
)

const Pi = 3.14159
const Greeting = "hi"
const MaxItems int64 = 1 << 40

var counter = 0
var names = []string{"x", "y"}

func bump() { counter++ }

func main() {
	fmt.Println(Red, Green, Blue, Color(7))
	fmt.Printf("%v %d\n", Blue, Blue)
	fmt.Println(KB, MB, GB)
	area := Pi * 2 * 2
	fmt.Println(area, Greeting, MaxItems)
	bump()
	bump()
	fmt.Println(counter, names)
	var f float64 = 3
	fmt.Println(f / 2)
	var d Weekday = 3
	fmt.Println(d + 1)
}

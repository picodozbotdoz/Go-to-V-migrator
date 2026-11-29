package main

import "fmt"

// Probes for %T on values whose dynamic type is decided at run time.
// Pointer values (*T) are deliberately absent: V cannot distinguish T from
// *T inside an interface (README known gap), so only value types are here.

type Point struct {
	X, Y int
}

type Iface interface{ Who() string }

type Impl struct{}

func (Impl) Who() string { return "impl" }

func mk(k int) any {
	switch k {
	case 0:
		return int(-5)
	case 1:
		return int8(3)
	case 2:
		return int16(300)
	case 3:
		return int32(70000)
	case 4:
		return int64(1) << 40
	case 5:
		return uint8(255)
	case 6:
		return uint16(65535)
	case 7:
		return uint32(4000000000)
	case 8:
		return uint64(1) << 50
	case 9:
		return float32(0.5)
	case 10:
		return float64(-1.25)
	case 11:
		return true
	case 12:
		return "text"
	case 13:
		return 'r'
	case 14:
		return byte(2)
	case 15:
		return []int{1}
	case 16:
		return []string{"a"}
	case 17:
		return map[string]int{"k": 1}
	case 18:
		return Point{X: 1, Y: 2}
	case 19:
		return Impl{}
	}
	return nil
}

func main() {
	for k := 0; k < 20; k++ {
		v := mk(k)
		fmt.Printf("%d: %T %v\n", k, v, v)
	}

	// through a non-empty interface
	var f Iface = Impl{}
	fmt.Printf("%T\n", f)

	// %T inside Sprintf text
	s := fmt.Sprintf("type=%T val=%v", mk(10), mk(10))
	fmt.Println(s)
}

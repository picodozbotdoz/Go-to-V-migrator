package main

import "fmt"

// Hexadecimal floats (%x/%X on floats): normalized 0x1.<frac>p<exp> with the
// exact mantissa (trailing zero nibbles stripped), subnormals renormalized
// like Go, and Go's "% x" per-byte hex for strings/byte slices with its
// lowercase-with-space quirk. Deterministic values only: shortest-repr %g
// divergence for extreme floats is a documented known gap.

type M float64

func main() {
	fmt.Printf("%x|%X|%x|%x|%x|%x\n", 3.5, 3.5, 5.0, 1.0, 0.0, -2.75)
	fmt.Printf("%x|%x\n", 1.0, 1024.0)
	fmt.Printf("%x|%x\n", 65536.0, 4503599627370497.0)
	fmt.Printf("%x|%x\n", 1e300, 1e-300)
	fmt.Printf("%x|%x\n", 1e-320, 5e-324)
	fmt.Printf("%x|%x\n", float32(1.5), float32(0.1))
	fmt.Printf("%x\n", M(2.5))
	fmt.Printf("%x\n", []float64{1.5, 2})
	fmt.Printf("%10.1x|\n", 3.5)

	// % x: sign-space on integers
	fmt.Printf("% x|% x|% x\n", 255, -255, 0)
	fmt.Printf("% x|% x\n", 65535, 1)

	// % x / % X on strings: per-byte hex, lowercase even for %X
	fmt.Printf("% x|% X\n", "ab", "ab")
	fmt.Printf("% x\n", []byte{1, 2})
	fmt.Printf("% x\n", []byte{255})
}

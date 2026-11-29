package main

import "fmt"

// Float precision coverage: %.Nv / %.Ng (significant digits, half-even
// rounding on the exact value, %e/%f style switch like strconv, trailing
// zeros stripped), exact %f with fixed decimals (half-even), %.Nx
// hexfloat with fixed digit count and rounding, and %b decimal-mantissa
// float form.

type M float64

func main() {
	// %.Nv: significant digits, half-even ties
	fmt.Printf("%.1v|%.1v|%.2v|%.2v|%.3v|%.0v|%.1v\n", 2.5, 3.5, 2.25, 2.35, 0.0625, 2.5, 0.35)
	fmt.Printf("%.2v|%.1v|%.3v|%.4v\n", 0.35, 0.35, 1234.5678, 1234.5678)
	fmt.Printf("%.1v|%.2v\n", 9.95, 1499.0)
	fmt.Printf("%.3v|%.0v|%.3v\n", 0.0, 0.0, -2.5)
	fmt.Printf("%.2v|%.2v\n", 1e300, 1e-300)
	fmt.Printf("%.1v\n", float32(2.5))
	fmt.Printf("%.10v\n", 0.1)
	fmt.Printf("%.2v|%.2v\n", 1499.5, 0.000125)
	fmt.Printf("%.2v|%v\n", 1.5, 2.5)

	// %.Ng precision
	fmt.Printf("%.4g|%.2g|%.1g|%.0g|%.3g\n", 123456.0, 1234.0, 0.35, 2.5, 123456.0)

	// exact %f (half-even: 0.25 -> 0.2, 0.125 -> 0.12)
	fmt.Printf("%.1f|%.2f|%.0f|%f|%.1f\n", 0.25, 0.125, 2.5, 3.25, 1.005)
	fmt.Printf("%.2f|%.3f\n", -0.005, 0.0005)
	fmt.Printf("%8.2f|%-8.2f|\n", 1.5, 1.5)

	// %.Nx hexfloat with rounding and zero-padding
	fmt.Printf("%.2x|%.0x|%.1x|%.3x|%.5x|%.15x|%.0x\n", 3.14159, 1.5, 1.0625, 1.0625, 3.14159, 3.14159, 1.9375)
	fmt.Printf("%.2X|%.3x|%.0x\n", 3.14159, -1.9375, 0.0)
	fmt.Printf("%.0x|%.1x\n", 2.75, 2.75)
	fmt.Printf("%.2x\n", float32(0.1))
	fmt.Printf("%.2x|%.2x\n", 3.25, 2.5)

	// %b: decimal mantissa times a power of two
	fmt.Printf("%b|%b|%b|%b|%b|%b\n", 2.5, 5.0, 0.0, -2.5, 1e300, 1e-320)
	fmt.Printf("%b|%b|%b\n", float32(1.5), float32(0), 5e-324)

	// named float keeps the same rendering
	fmt.Printf("%v|%.1v|%x|%b\n", M(2.5), M(2.5), M(2.5), M(2.5))
}

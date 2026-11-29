package main

import "fmt"

// Hexadecimal floats (%x/%X/%b on floats) through BOTH paths: the static
// path (constant format string, concrete argument type) and the dynamic
// path (format string only known at run time, value routed through
// go2v.sprintf/fmt_arg). Every pair must be identical.

type Meter float64

func main() {
	f64vals := []float64{3.5, 5.0, 1.0, 0.0, -2.75, 1.5, 1.9375, 15.9375, 3.14159, 1e300, 1e-300, 1e-320, 5e-324, 65536.0, 4503599627370497.0}
	forms := []string{"%x", "%X", "%.0x", "%.1x", "%.2x", "%.3x", "%.5x", "%.15x", "%b", "%10.2x"}
	f := make([]string, len(forms))
	copy(f, forms)

	for _, v := range f64vals {
		a := fmt.Sprintf("%x|%X|%.0x|%.1x|%.2x|%.3x|%.5x|%.15x|%b|%10.2x", v, v, v, v, v, v, v, v, v, v)
		b := fmt.Sprintf(f[0], v) + "|" + fmt.Sprintf(f[1], v) + "|" + fmt.Sprintf(f[2], v) + "|" + fmt.Sprintf(f[3], v) + "|" + fmt.Sprintf(f[4], v) + "|" + fmt.Sprintf(f[5], v) + "|" + fmt.Sprintf(f[6], v) + "|" + fmt.Sprintf(f[7], v) + "|" + fmt.Sprintf(f[8], v) + "|" + fmt.Sprintf(f[9], v)
		fmt.Println(a)
		fmt.Println(b)
		fmt.Println(a == b)
	}

	// float32 (different mantissa width and bias)
	g32 := []float32{1.5, 0.1, 3.25, 2.5, 0}
	for _, v := range g32 {
		a := fmt.Sprintf("%x|%X|%.0x|%.2x|%.5x|%b", v, v, v, v, v, v)
		b := fmt.Sprintf(f[0], v) + "|" + fmt.Sprintf(f[1], v) + "|" + fmt.Sprintf(f[2], v) + "|" + fmt.Sprintf(f[4], v) + "|" + fmt.Sprintf(f[6], v) + "|" + fmt.Sprintf(f[8], v)
		fmt.Println(a)
		fmt.Println(b)
		fmt.Println(a == b)
	}

	// named float keeps the same rendering through both paths
	m := Meter(3.5)
	a := fmt.Sprintf("%x|%.2x|%b", m, m, m)
	fv := "%x|%.2x|%b"
	b := fmt.Sprintf(fv, m, m, m)
	fmt.Println(a)
	fmt.Println(b)
	fmt.Println(a == b)

	// inside strings and with other verbs
	s := fmt.Sprintf("v=%x [%x] w=%.1x", 2.75, -2.75, 2.75)
	fvx := "v=%x [%x] w=%.1x"
	b2 := fmt.Sprintf(fvx, 2.75, -2.75, 2.75)
	fmt.Println(s)
	fmt.Println(b2)
	fmt.Println(s == b2)
}

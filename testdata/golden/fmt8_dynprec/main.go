package main

import "fmt"

// The float precision matrix (%.Nf / %.Ne / %.Ng / %.Nv) formatted through
// BOTH paths: the static path (constant format string, concrete argument
// type) and the dynamic path (format string only known at run time, value
// routed through go2v.sprintf/fmt_arg). Every pair must be identical.
//
// Dynamic calls are non-variadic (fmt.Sprintf(f, value) with f a variable)
// so the value reaches fmt_arg directly as a boxed basic type.

type Meter float64

func main() {
	d64 := 2.35
	// ties: binary values below/above the decimal tie, exact halves
	vals := []float64{2.5, 3.5, 2.25, 2.35, 0.0625, 0.35, 9.95, 1499.0, 1499.5, 1234.5678, 0.000125, 1e300, 1e-300, -0.005, 2.5}
	for _, v := range vals {
		a := fmt.Sprintf("%.1g|%.2g|%.3g|%.1v|%.2v|%.1f|%.2f|%.3f|%.1e|%.2e|%g|%.4G", v, v, v, v, v, v, v, v, v, v, v, v)
		f1 := "%.1g"
		f2 := "%.2g"
		f3 := "%.3g"
		f4 := "%.1v"
		f5 := "%.2v"
		f6 := "%.1f"
		f7 := "%.2f"
		f8 := "%.3f"
		f9 := "%.1e"
		f10 := "%.2e"
		f11 := "%g"
		f12 := "%.4G"
		b := fmt.Sprintf(f1, v) + "|" + fmt.Sprintf(f2, v) + "|" + fmt.Sprintf(f3, v) + "|" + fmt.Sprintf(f4, v) + "|" + fmt.Sprintf(f5, v) + "|" + fmt.Sprintf(f6, v) + "|" + fmt.Sprintf(f7, v) + "|" + fmt.Sprintf(f8, v) + "|" + fmt.Sprintf(f9, v) + "|" + fmt.Sprintf(f10, v) + "|" + fmt.Sprintf(f11, v) + "|" + fmt.Sprintf(f12, v)
		fmt.Println(a)
		fmt.Println(b)
		fmt.Println(a == b)
	}

	// float32 precision
	g := float32(0.1)
	a := fmt.Sprintf("%.2g|%.1v|%.3f|%.2e|%g", g, g, g, g, g)
	f1 := "%.2g"
	f2 := "%.1v"
	f3 := "%.3f"
	f4 := "%.2e"
	b := fmt.Sprintf(f1, g) + "|" + fmt.Sprintf(f2, g) + "|" + fmt.Sprintf(f3, g) + "|" + fmt.Sprintf(f4, g) + "|" + fmt.Sprintf(f11g(), g)
	fmt.Println(a)
	fmt.Println(b)
	fmt.Println(a == b)

	// named float keeps the same rendering through both paths
	m := Meter(1499.0)
	a = fmt.Sprintf("%.2g|%v|%.1f", m, m, m)
	fv := "%.2g|%v|%.1f"
	b = fmt.Sprintf(fv, m, m, m)
	fmt.Println(a)
	fmt.Println(b)
	fmt.Println(a == b)

	// default precisions still match (%f -> 6, %e -> 6)
	a = fmt.Sprintf("%f|%e|%G", d64, d64, 1500.0)
	fv2 := "%f|%e|%G"
	b = fmt.Sprintf(fv2, d64, d64, 1500.0)
	fmt.Println(a)
	fmt.Println(b)
	fmt.Println(a == b)
}

func f11g() string { return "%g" }

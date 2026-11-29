package main

import "fmt"

func main() {
	fmt.Println("Hello, World!")
	fmt.Println("sum:", 1+2, true, 3.5, 'x')
	fmt.Print("no", "space", 1, 2, "\n")
	fmt.Printf("%d|%5d|%-5d|%05d|%s|%10s|%-6s|%v\n", 42, 42, 42, 42, "go", "right", "left", []int{1, 2})
	fmt.Printf("%.2f %8.3f %t %c %q %x %X %%\n", 3.14159, 2.5, false, 'A', "q\"s", 255, "hi")
	fmt.Println(1e6, 123456.0, 0.000012, 1.5e-7, 100.0, -2.25)
}

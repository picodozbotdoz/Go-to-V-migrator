package main

import (
	"fmt"
	"path/filepath"
)

func main() {
	// Abs of a relative path: result is cwd-dependent, so only cwd-free
	// properties are printed
	a, err := filepath.Abs("sub/../file.txt")
	if err != nil {
		fmt.Println("unexpected error", err)
		return
	}
	fmt.Println("ends with file.txt:", filepath.Base(a) == "file.txt")
	fmt.Println("no dotdot:", !hasDotDot(a))

	// Abs of an absolute path is fully deterministic
	b, err2 := filepath.Abs("/tmp/../usr/x")
	if err2 != nil {
		fmt.Println("unexpected error2", err2)
		return
	}
	fmt.Println("b", b)

	// same-directory identities hold in any cwd
	c1, _ := filepath.Abs(".")
	c2, _ := filepath.Abs("./x/..")
	fmt.Println("same dir:", c1 == c2)

	// FromSlash on Unix returns the path unchanged
	fmt.Println("fromslash", filepath.FromSlash("a/b/c"), filepath.FromSlash("/x//y"), filepath.FromSlash("no/slash/../mix"))
}

func hasDotDot(p string) bool {
	for i := 0; i+1 < len(p); i++ {
		if p[i] == '.' && p[i+1] == '.' {
			return true
		}
	}
	return false
}

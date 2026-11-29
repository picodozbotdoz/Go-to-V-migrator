// Exercises the translated path package: Clean/Join/Split/Base/Dir/Ext and
// shell-style Match patterns including malformed-pattern errors.
package main

import (
	"errors"
	"fmt"
	"path"
)

func main() {
	// Clean edge cases
	for _, p := range []string{
		"", "/", ".", "..", "/..", "../..", "a/b", "a//b", "a/./b", "a/../b",
		"/a/b/../..", "a/b/../../c", "./a", "../a", "a/", "/a/", "a/..",
		"/a/../..", "0", "//", "///a///", "/././a/./.",
	} {
		fmt.Printf("Clean(%q) = %q\n", p, path.Clean(p))
	}

	// Split keeps the property dir+file == path
	for _, p := range []string{"", "/", "a", "a/b", "a/b/", "/a/b", "//"} {
		dir, file := path.Split(p)
		fmt.Printf("Split(%q) = %q + %q joined=%q\n", p, dir, file, dir+file == p)
	}

	// Join variadic incl. empties
	fmt.Printf("Join = %q\n", path.Join("a", "b", "c"))
	fmt.Printf("Join = %q\n", path.Join("a", "", "//b", "c/"))
	fmt.Printf("Join = %q\n", path.Join())
	fmt.Printf("Join = %q\n", path.Join("", ""))
	fmt.Printf("Join = %q\n", path.Join("../a", "b/../c"))

	// Ext / Base / Dir / IsAbs
	for _, p := range []string{"a/b/c.go", "a/b.c/d", ".bashrc", "a/", "/", "a.ext/", "a.b.c", "noext"} {
		fmt.Printf("Ext(%q) = %q\n", p, path.Ext(p))
	}
	for _, p := range []string{"", "/", "//", "a/b", "/a/b/", "a/./", ".."} {
		fmt.Printf("Base(%q) = %q Dir(%q) = %q\n", p, path.Base(p), p, path.Dir(p))
	}
	fmt.Println(path.IsAbs("/a"), path.IsAbs("a"), path.IsAbs(""))

	// Match patterns
	pairs := [][2]string{
		{"*", "a"}, {"*", ""}, {"*", "/"}, {"a/*", "a/b/c"}, {"a/*/c", "a/b/c"},
		{"a*b*c*d*e*/f", "axbxcxdxe/xxf"}, {"a*b*c*d*e*/f", "axbxcxdxexxx/fff"},
		{"*x", "xxx"}, {"?at", "cat"}, {"?", "/"}, {"[a-c]at", "bat"},
		{"[a-c]at", "dat"}, {"[^a-c]at", "dat"}, {"[]a", "]"}, {"[-]", "-"},
		{"a\\*b", "a*b"}, {"a\\*b", "axb"}, {"a?b", "a/b"}, {"*", "*"},
		{"[", "a"}, {"[a-", "a"}, {"\\", "a"}, {"x[", "x"}, {"ab*c", "abqrc"},
	}
	for _, pr := range pairs {
		ok, err := path.Match(pr[0], pr[1])
		if err != nil {
			fmt.Printf("Match(%q, %q) err=%v bad=%v\n", pr[0], pr[1], err, errors.Is(err, path.ErrBadPattern))
			continue
		}
		fmt.Printf("Match(%q, %q) = %v\n", pr[0], pr[1], ok)
	}

	// unicode in patterns and names
	ok, err := path.Match("å*", "äpple")
	fmt.Println("unicode match:", ok, err)
}

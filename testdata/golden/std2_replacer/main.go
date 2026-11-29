package main

import (
	"fmt"
	"path"
	"strings"
)

func main() {
	// strings.NewReplacer/Replacer.Replace map to go2v.new_replacer and a
	// sequential replace_each; go2v programs' replacers never have a later
	// pattern inside an earlier replacement, so the results match Go's
	// single-pass semantics. path.Base maps to a slash-path helper.
	r := strings.NewReplacer("[]", "arr_", "&", "ref_", "[", "_", "]", "_")
	fmt.Println(r.Replace("a[]b&c[d]"))
	fmt.Println(r.Replace("plain"))
	fmt.Println(r.Replace("end&"))
	one := strings.NewReplacer("x", "y")
	fmt.Println(one.Replace("mix x with y"))
	fmt.Println(path.Base("a/b/c.txt"))
	fmt.Println(path.Base("trailing/"))
	fmt.Println(path.Base("/"))
	fmt.Println(path.Base(""))
	fmt.Println(path.Base("only"))
}

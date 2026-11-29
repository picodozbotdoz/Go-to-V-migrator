// map[error]V and map[any]V keys: Go compares interface keys by dynamic
// type and value — struct error values by fields, pointer errors by
// identity, builtin values under any by value, int distinct from int64.
package main

import (
	"errors"
	"fmt"
	"sort"
)

type CodeErr struct{ code int }

func (e CodeErr) Error() string { return fmt.Sprintf("code %d", e.code) }

type PtrErr struct{ msg string }

func (e *PtrErr) Error() string { return e.msg }

type Pt struct {
	x int
	y string
}

func main() {
	// error keys: struct impls compare by field values
	errs := map[error]string{}
	errs[CodeErr{code: 1}] = "one"
	errs[CodeErr{code: 2}] = "two"
	errs[CodeErr{code: 1}] = "ONE" // equal value overwrites
	v, ok := errs[CodeErr{code: 1}]
	fmt.Println(v, ok, len(errs))
	w, ok2 := errs[CodeErr{code: 9}]
	fmt.Println(w == "", ok2, len(errs))

	// pointer impls compare by identity
	p1, p2 := &PtrErr{msg: "a"}, &PtrErr{msg: "a"}
	errs[p1] = "p1"
	errs[p2] = "p2"
	fmt.Println(len(errs), errs[p1], errs[p2])
	errs[p1] = "P1"
	fmt.Println(errs[p1], errs[p2], len(errs))

	// nil error key: all nils are one key
	var nilErr error
	errs[nilErr] = "null"
	w3, ok3 := errs[nilErr]
	fmt.Println(w3, ok3, len(errs))
	delete(errs, nilErr)
	fmt.Println(len(errs))

	// two fresh errors.New values are distinct keys despite equal text
	errs[errors.New("dup")] = "first"
	errs[errors.New("dup")] = "second"
	fmt.Println(len(errs))

	// ranging: sorted Error() strings for deterministic output
	var lines []string
	for k := range errs {
		lines = append(lines, k.Error())
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Println(l)
	}

	// any keys: builtin values compare by value and by dynamic type
	anys := map[any]string{}
	anys[1] = "int1"
	anys[2] = "int2"
	anys[1] = "INT1"
	anys["1"] = "str1"
	anys[true] = "bool"
	anys[1.5] = "float"
	anys[int64(1)] = "i64-1" // distinct dynamic type from int(1)
	anys[byte(7)] = "u8-7"
	anys[7] = "int7"
	fmt.Println(anys[1], anys[2], anys["1"], anys[true], anys[1.5])
	fmt.Println(anys[int64(1)], anys[1], anys[byte(7)], anys[7], len(anys))

	// struct keys under any compare by fields
	anys[Pt{x: 1, y: "p"}] = "pt"
	anys[Pt{x: 1, y: "p"}] = "PT"
	anys[Pt{x: 2, y: "p"}] = "pt2"
	fmt.Println(anys[Pt{x: 1, y: "p"}], anys[Pt{1, "p"}], anys[Pt{2, "p"}], len(anys))

	// nil any key
	var nilAny any
	anys[nilAny] = "nothing"
	w4, ok4 := anys[nilAny]
	fmt.Println(w4, ok4, len(anys))
	delete(anys, nilAny)
	fmt.Println(len(anys))

	// string keys with the same text as numbers stay distinct
	anys["7"] = "str7"
	fmt.Println(anys["7"], anys[7], anys[byte(7)])
}

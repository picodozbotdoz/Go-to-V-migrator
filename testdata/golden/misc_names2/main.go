// Identifiers that collide with V builtins and special names:
// a package-local function named error/none/it/print, locals named err,
// Stringer/Error method naming and their explicit calls.
package main

import (
	"errors"
	"fmt"
)

// a Go method named error (V builtin IError.error name)
func (n Named) error() string { return fmt.Sprintf("error<%s>", n.name) }

// function named none (V keyword)
func none(id int) string { return fmt.Sprintf("none<%d>", id) }

// function named it (V renamed)
func it(id int) string { return fmt.Sprintf("it<%d>", id) }

// function named print (V builtin)
func print(id int) string { return fmt.Sprintf("print<%d>", id) }

type (
	// type named Result (V reserved type)
	Result struct{ code int }
	// type named Builder (V reserved type)
	Builder struct{ n int }
	// type named Params
	Params struct{}
	// Weird has a non-error Error method (int result)
	Weird struct{}
)

type Named struct {
	name string
	err  string // field named err
	it   int    // field named it
}

// Stringer: String becomes V .str() and fmt uses it
func (n Named) String() string { return "Named{" + n.name + " err=" + n.err + "}" }

// Str collides with the renamed String: must dedupe
func (n Named) Str() string { return "str-" + n.name }

// a method named Error on a type that does NOT implement Go error
func (w Weird) Error() int { return 42 }

// a Stringer-shaped method with parameters (not fmt's Stringer): named String
func (p Params) String(prefix string) string { return prefix + "-params" }

func (r Result) String() string { return fmt.Sprintf("Result{%d}", r.code) }

func (b Builder) String() string { return fmt.Sprintf("Builder{%d}", b.n) }

// custom Go error type with an Error method
type FailErr struct{ msg string }

func (e *FailErr) Error() string { return "fail: " + e.msg }

func mightFail(bad bool) (int, error) {
	if bad {
		return 0, &FailErr{msg: "boom"}
	}
	return 7, nil
}

// the classic err pattern (folded to V result calls)
func folded(bad bool) int {
	v, err := mightFail(bad)
	if err != nil {
		fmt.Println("folded err:", err)
		return -1
	}
	return v * 2
}

// err used as an ordinary local value
func plainErr(bad bool) error {
	var err error
	if bad {
		err = errors.New("plain failure")
	}
	fmt.Println("plainErr isNil:", err == nil)
	return err
}

// err passed around, wrapped by fmt
func report(bad bool) string {
	err := plainErr(bad)
	if err != nil {
		return "report: " + err.Error()
	}
	return "report: ok"
}

// a local variable named error (shadows the error type only here)
func shadowError() string {
	error := "shadowed"
	if error != "" {
		return "shadow:" + error
	}
	return "shadow:"
}

func main() {
	fmt.Println(none(2), it(3), print(4))

	n := Named{name: "zed", err: "bad", it: 5}
	fmt.Println(n)                       // Stringer
	fmt.Println(n.String())              // explicit str()
	fmt.Println(n.error())               // method named error
	fmt.Println(n.Str())                 // dedup name
	fmt.Println(Weird{}.Error())         // non-error Error method, explicit call
	fmt.Println(Params{}.String("pre-")) // String with params
	fmt.Println(shadowError())           // local named error
	fmt.Printf("%v|%s|%q\n", n, n, n)

	fmt.Println(Result{code: 3}, Builder{n: 4})

	fmt.Println(folded(true), folded(false))
	fmt.Println(report(true))
	fmt.Println(report(false))

	// error values as interface data
	var errs [3]error
	errs[0] = &FailErr{msg: "a"}
	errs[1] = errors.New("b")
	errs[2] = nil
	for i, e := range errs {
		if e == nil {
			fmt.Println(i, "nil")
		} else {
			fmt.Println(i, e.Error(), "|", e)
		}
	}

	// local named it holding a loop index
	it := 0
	for _, s := range []string{"x", "yy"} {
		it += len(s)
	}
	fmt.Println(it)
}

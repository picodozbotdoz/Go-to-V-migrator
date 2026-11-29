// Go identifiers that collide with V keywords and reserved words:
// package functions, variables, types, struct fields, methods,
// interface methods, params, locals and loop labels.
package main

import "fmt"

// package-level funcs whose Go names are V keywords
func match(x int) int { return x * 2 }

func lock(x int) int { return x + 3 }

func asm(x int) int { return x - 1 }

func atomic(x int) int { return x * x }

func sql(x int) int { return x + 100 }

func none(x int) int { return x - 5 }

func mut(x int) int { return x + 7 }

func pub(x int) int { return x * 3 }

func enum(x int) int { return x + 11 }

func union(x int) int { return x - 2 }

func shared(x int) int { return x * 4 }

func static(x int) int { return x + 13 }

func volatile(x int) int { return x - 9 }

func spawn(x int) int { return x + 17 }

func is(x int) int { return x + 19 }

func in(x int) int { return x + 23 }

func or(x int) int { return x + 29 }

func as(x int) int { return x + 31 }

func assert(x int) int { return x + 37 }

func unsafe(x int) int { return x + 41 }

func sizeof(x int) int { return x + 43 }

func typeof(x int) int { return x + 47 }

func isreftype(x int) int { return x + 53 }

func rlock(x int) int { return x + 59 }

func channel(x int) int { return x + 61 } // not a V keyword: must keep its name

func key(x int) int { return x + 67 }

func index(x int) int { return x + 71 }

func it(x int) int { return x + 73 }

func err(x int) int { return x + 79 }

// package-level vars with keyword names
var unionVar, sharedVar int = 101, 202

var noneVar string = "none-var"

// types whose PascalCase V names are reserved words in V
type None struct{ v int }

type Error struct{ v int }

type String struct{ v int }

type Time struct{ v int }

type Key struct{ v int }

// struct with keyword-named fields (V wants them renamed)
type Holder struct {
	match   int
	lock    int
	sql     int
	none    int
	mut     int
	typ     int // named Type: V wants type_
	in      int
	is      int
	channel int
	key     int
	index   int
	it      int
	unsafe  int
	assert  int
	spawn   int
}

// methods named after V keywords (on a type with plain fields)
type Job struct{ id int }

func (j Job) Match() int { return j.id * 2 }

func (j Job) Type() int { return j.id + 1 }

func (j Job) None() string { return fmt.Sprint(j.id, "-method") }

func (j *Job) SetLock(v int) { j.id = v }

// interface with keyword-named methods
type Runner interface {
	Match() int
	None() string
}

func describe(r Runner) string {
	return fmt.Sprintf("%d %s", r.Match(), r.None())
}

func main() {
	fmt.Println(match(1), lock(2), asm(3), atomic(4), sql(5))
	fmt.Println(none(6), mut(7), pub(8), enum(9), union(10))
	fmt.Println(shared(11), static(12), volatile(13), spawn(14))
	fmt.Println(is(15), in(16), or(17), as(18), assert(19))
	fmt.Println(unsafe(20), sizeof(21), typeof(22), isreftype(23))
	fmt.Println(rlock(24), channel(25), key(26), index(27), it(28), err(29))
	fmt.Println(unionVar, sharedVar, noneVar)

	fmt.Println(None{v: 1}.v, Error{v: 2}.v, String{v: 3}.v, Time{v: 4}.v, Key{v: 5}.v)

	h := Holder{match: 1, lock: 2, sql: 3, none: 4, mut: 5, typ: 6, in: 7, is: 8, channel: 9, key: 10, index: 11, it: 12, unsafe: 13, assert: 14, spawn: 15}
	fmt.Println(h.match+h.lock+h.sql, h.typ, h.channel+h.key+h.index, h.it, h.unsafe+h.assert+h.spawn)

	j := Job{id: 40}
	j.SetLock(41)
	fmt.Println(j.Match(), j.Type(), j.None())
	fmt.Println(describe(j))

	// locals and params with keyword names
	matchSum := 0
	for _, mv := range []int{1, 2, 3} {
		matchSum += lock(mv) + mv
	}
	fmt.Println(matchSum)
	printHolder(h)

	// labeled loop whose labels are V keywords
match:
	for i := 0; i < 3; i++ {
	sql:
		for j := 0; j < 3; j++ {
			if j == 2 {
				continue match
			}
			if i == 2 {
				break sql
			}
			matchSum += i*10 + j
		}
	}
	fmt.Println(matchSum)
}

func printHolder(none Holder) {
	// param and locals named after V keywords
	sql := none.lock
	match := none.sql
	fmt.Println(sql+match, none.mut, match-1)
}

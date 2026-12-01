module main

import gen

fn main() {
	r := gen.Res[int]{
		val: 3
	}
	println(r.val)
	println(r.err is none)
}

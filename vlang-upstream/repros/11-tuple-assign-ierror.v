fn f() !int {
	mut a := 1
	mut e := IError(none)
	a, e = a + 1, error('boom')
	if e.msg() != '' {
		return e
	}
	return a
}

fn main() {
	x := f() or {
		println('err: ${err}')
		return
	}
	println(x)
}

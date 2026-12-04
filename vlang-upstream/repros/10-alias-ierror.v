type Code = int

fn (c Code) msg() string {
	return 'code ${int(c)}'
}

fn (c Code) code() int {
	return int(c)
}

fn fail() ! {
	return IError(Code(7))
}

fn main() {
	fail() or { println(err.msg()) }
}

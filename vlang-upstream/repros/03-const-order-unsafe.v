const b = unsafe { a }
const a = f()

fn f() int {
	return 42
}

fn main() {
	println(b)
}

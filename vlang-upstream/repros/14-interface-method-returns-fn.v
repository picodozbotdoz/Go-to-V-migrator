interface Maker {
	make() fn () int
}
struct Mk {}
fn (m Mk) make() fn () int {
	return fn () int { return 9 }
}
fn main() {
	mk := Maker(Mk{})
	f := mk.make()
	println(f())
}

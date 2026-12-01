interface Shower {
	show() string
}

struct Aa {}

fn (a Aa) show() string {
	return 'Aa'
}

struct Bb {}

fn (b Bb) show() string {
	return 'Bb'
}

fn h[T](x T) T {
	return x
}

fn conv[T](x T) string {
	s := Shower(h(x))
	return s.show()
}

fn main() {
	println(conv(Aa{}))
	println(conv(Bb{}))
}

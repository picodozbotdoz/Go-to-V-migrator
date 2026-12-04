// generic closure: struct literal uses first instance
struct Box[T] {
	v T
}

fn wrap[T](x T) string {
	f := fn [x] [T]() string {
		b := Box[T]{
			v: x
		}
		return typeof(b).name
	}
	return f()
}

fn main() {
	println(wrap[int](1))
	println(wrap[string]('a'))
}

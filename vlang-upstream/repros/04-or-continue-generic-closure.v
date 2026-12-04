fn get[T](x T) !T {
	return x
}

fn each[T](xs []T) int {
	mut n := 0
	for x in xs {
		y := get(x) or { continue }
		g := fn [y] [T]() T {
			return y
		}
		_ = g()
		n++
	}
	return n
}

fn main() {
	println(each([1, 2, 3]))
	println(each(['a']))
}

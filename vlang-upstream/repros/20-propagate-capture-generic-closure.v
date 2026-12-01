fn get[T](x T) !T {
	return x
}

fn twice[T](x T) !T {
	q := get(x)!
	g := fn [q] [T]() T {
		return q
	}
	return g()
}

fn main() {
	println(twice(1)!)
	println(twice('s')!)
}

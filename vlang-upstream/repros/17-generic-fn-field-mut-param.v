struct Holder[T] {
	f fn (T) T = unsafe { nil }
}

fn call[T](mut h Holder[T], x T) T {
	return h.f(x)
}

fn main() {
	mut h := Holder[int]{
		f: fn (x int) int {
			return x * 2
		}
	}
	println(call(mut h, 21))
}

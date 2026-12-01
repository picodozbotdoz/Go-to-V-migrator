// Shim for Go's cmp package.
module go_cmp

pub fn compare[T](x T, y T) int {
	if x < y {
		return -1
	}
	if x > y {
		return 1
	}
	return 0
}

pub fn less[T](x T, y T) bool {
	return x < y
}

// or_ mirrors cmp.Or: the first argument that is not the zero value.
pub fn or_[T](vals ...T) T {
	z := T{}
	for v in vals {
		if v != z {
			return v
		}
	}
	return z
}

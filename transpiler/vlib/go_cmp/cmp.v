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

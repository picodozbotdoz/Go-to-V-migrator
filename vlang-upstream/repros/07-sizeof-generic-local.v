fn sz[T](x T) int {
	y := x
	return int(sizeof(y))
}

fn main() {
	println(sz(u8(1)))
	println(sz(u64(1)))
	println(sz([4]u64{}))
}

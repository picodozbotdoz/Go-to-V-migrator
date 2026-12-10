interface Any {}

fn key(k Any) string {
	if k is string {
		return 's:' + (k as string).str()
	}
	return '?'
}

fn main() {
	println(key(Any('hi')))
}

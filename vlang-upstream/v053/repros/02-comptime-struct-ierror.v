struct Item {
	x int
}

fn kind[T](x T) string {
	$if T is $struct {
		return 'struct'
	} $else {
		return 'other'
	}
}

fn main() {
	s := Item{1}
	println(kind(s))
	println(kind(&s))
	println(kind(IError(none)))
}

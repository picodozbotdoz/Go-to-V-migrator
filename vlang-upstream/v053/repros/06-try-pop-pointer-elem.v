struct Item {
	x int
}

fn main() {
	ch := chan &Item{cap: 1}
	s := &Item{7}
	ch <- s
	mut rv := &Item(unsafe { nil })
	ok := ch.try_pop(mut rv)
	println(ok)
	println(rv.x)
}

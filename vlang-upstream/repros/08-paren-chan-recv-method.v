interface Namer {
	name() string
}

struct Dog {
	n string
}

fn (d Dog) name() string {
	return d.n
}

fn main() {
	ch := chan Namer{cap: 2}
	ch <- Namer(Dog{'a'})
	ch <- Namer(Dog{'b'})
	println((<-ch).name())
	println(ch.len)
}

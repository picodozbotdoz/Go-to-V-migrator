struct Ptr {
	p voidptr
}

fn id(x Ptr) voidptr {
	return x.p
}

fn main() {
	a := 1
	b := 2
	println(id(unsafe { Ptr{ p: &a } }) == id(unsafe { Ptr{ p: &b } }))
	println((id(unsafe { Ptr{ p: &a } })) == id(unsafe { Ptr{ p: &b } }))
}

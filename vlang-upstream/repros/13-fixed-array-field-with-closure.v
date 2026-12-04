struct Rec {
	f  [2]int
	cb fn () int = unsafe { nil }
}

fn main() {
	x := 5
	r := &Rec{
		f:  [1, 2]!
		cb: fn [x] () int {
			return x
		}
	}
	println(r.f)
	println(r.cb())
}

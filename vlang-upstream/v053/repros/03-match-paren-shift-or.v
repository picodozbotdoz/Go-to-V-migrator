fn main() {
	a := 1
	b := 2
	match (a << 4) | b {
		18 { println('ok') }
		else { println('else') }
	}
}

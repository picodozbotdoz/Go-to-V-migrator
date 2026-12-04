fn main() {
	mut n := 0
	switch: for i in 0 .. 3 {
		for j in 0 .. 3 {
			if j == 1 {
				continue switch
			}
			n += i + j
		}
	}
	println(n)
}

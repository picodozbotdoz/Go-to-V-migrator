struct Opts {
	n int
}

type Cb = fn (Opts) int

interface Runner {
	run(cb Cb) int
}

struct Rn {}

fn (r Rn) run(cb Cb) int {
	return cb(Opts{4})
}

fn main() {
	x := Runner(Rn{})
	println(x.run(fn (o Opts) int {
		return o.n
	}))
}

@[heap]
struct Msg {
	n int
	s string
}

fn main() {
	ch := chan Msg{cap: 1}
	ch <- Msg{1, 'x'}
	select {
		m := <-ch {
			println(m.n)
		}
	}
}

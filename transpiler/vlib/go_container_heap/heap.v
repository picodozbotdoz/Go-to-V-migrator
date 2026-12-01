// Shim for container/heap (same algorithm as Go's).
module go_container_heap

import go2v

pub interface Interface {
mut:
	len() int
	less(i int, j int) bool
	swap(i int, j int)
	push(x go2v.Any)
	pop() go2v.Any
}

pub fn init_(mut h Interface) {
	n := h.len()
	for i := n / 2 - 1; i >= 0; i-- {
		down(mut h, i, n)
	}
}

pub fn push(mut h Interface, x go2v.Any) {
	h.push(x)
	up(mut h, h.len() - 1)
}

pub fn pop(mut h Interface) go2v.Any {
	n := h.len() - 1
	h.swap(0, n)
	down(mut h, 0, n)
	return h.pop()
}

pub fn remove(mut h Interface, i int) go2v.Any {
	n := h.len() - 1
	if n != i {
		h.swap(i, n)
		if !down(mut h, i, n) {
			up(mut h, i)
		}
	}
	return h.pop()
}

pub fn fix(mut h Interface, i int) {
	if !down(mut h, i, h.len()) {
		up(mut h, i)
	}
}

fn up(mut h Interface, j_ int) {
	mut j := j_
	for {
		i := (j - 1) / 2
		if i == j || !h.less(j, i) {
			break
		}
		h.swap(i, j)
		j = i
	}
}

fn down(mut h Interface, i0 int, n int) bool {
	mut i := i0
	for {
		j1 := 2 * i + 1
		if j1 >= n || j1 < 0 {
			break
		}
		mut j := j1
		j2 := j1 + 1
		if j2 < n && h.less(j2, j1) {
			j = j2
		}
		if !h.less(j, i) {
			break
		}
		h.swap(i, j)
		i = j
	}
	return i > i0
}

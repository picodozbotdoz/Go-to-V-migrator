// Shim for Go's slices package (generic functions over V arrays).
module go_slices

pub fn binary_search_func[E, T](x []E, target T, cmp fn (E, T) int) (int, bool) {
	mut i, mut j := 0, x.len
	for i < j {
		h := int(u32(i + j) >> 1)
		if cmp(x[h], target) < 0 {
			i = h + 1
		} else {
			j = h
		}
	}
	return i, i < x.len && cmp(x[i], target) == 0
}

pub fn binary_search[E](x []E, target E) (int, bool) {
	mut i, mut j := 0, x.len
	for i < j {
		h := int(u32(i + j) >> 1)
		if x[h] < target {
			i = h + 1
		} else {
			j = h
		}
	}
	return i, i < x.len && x[i] == target
}

pub fn contains[E](s []E, v E) bool {
	return v in s
}

pub fn index[E](s []E, v E) int {
	for i, x in s {
		if x == v {
			return i
		}
	}
	return -1
}

pub fn index_func[E](s []E, f fn (E) bool) int {
	for i, x in s {
		if f(x) {
			return i
		}
	}
	return -1
}

pub fn contains_func[E](s []E, f fn (E) bool) bool {
	return index_func(s, f) >= 0
}

pub fn reverse[E](mut s []E) {
	mut i, mut j := 0, s.len - 1
	for i < j {
		s[i], s[j] = s[j], s[i]
		i++
		j--
	}
}

pub fn sort[E](mut s []E) {
	s.sort(a < b)
}

pub fn sort_func[E](mut s []E, cmp fn (E, E) int) {
	s.sort_with_compare(fn [cmp] [E](a &E, b &E) int {
		return cmp(*a, *b)
	})
}

pub fn sort_stable_func[E](mut s []E, cmp fn (E, E) int) {
	// insertion sort keeps equal elements in order
	for i in 1 .. s.len {
		mut j := i
		for j > 0 && cmp(s[j], s[j - 1]) < 0 {
			s[j], s[j - 1] = s[j - 1], s[j]
			j--
		}
	}
}

pub fn equal[E](a []E, b []E) bool {
	return a == b
}

pub fn clone[E](s []E) []E {
	return s.clone()
}

pub fn delete[E](s []E, i int, j int) []E {
	mut out := s[..i].clone()
	out << s[j..]
	return out
}

pub fn insert[E](s []E, i int, v ...E) []E {
	mut out := s[..i].clone()
	out << v
	out << s[i..]
	return out
}

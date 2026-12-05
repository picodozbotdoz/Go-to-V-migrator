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
	for x in s {
		if x == v {
			return true
		}
	}
	return false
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

pub fn sort_[E](mut s []E) {
	s.sort(a < b)
}

pub fn sort_func[E](mut s []E, cmp fn (E, E) int) {
	sort_stable_func[E](mut s, cmp)
}

// sort_stable_func is a merge sort (stable, O(n log n)).
pub fn sort_stable_func[E](mut s []E, cmp fn (E, E) int) {
	if s.len < 2 {
		return
	}
	mut buf := s.clone()
	merge_sort[E](mut s, mut buf, 0, s.len, cmp)
}

fn merge_sort[E](mut s []E, mut buf []E, lo int, hi int, cmp fn (E, E) int) {
	if hi - lo < 2 {
		return
	}
	mid := (lo + hi) / 2
	merge_sort[E](mut s, mut buf, lo, mid, cmp)
	merge_sort[E](mut s, mut buf, mid, hi, cmp)
	mut i, mut j, mut k := lo, mid, lo
	for i < mid && j < hi {
		if cmp(s[j], s[i]) < 0 {
			buf[k] = s[j]
			j++
		} else {
			buf[k] = s[i]
			i++
		}
		k++
	}
	for i < mid {
		buf[k] = s[i]
		i++
		k++
	}
	for j < hi {
		buf[k] = s[j]
		j++
		k++
	}
	for x in lo .. hi {
		s[x] = buf[x]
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

pub fn equal_func[E, F](a []E, b []F, eq fn (E, F) bool) bool {
	if a.len != b.len {
		return false
	}
	for i, x in a {
		if !eq(x, b[i]) {
			return false
		}
	}
	return true
}

pub fn is_sorted_func[E](s []E, cmp fn (E, E) int) bool {
	for i := s.len - 1; i > 0; i-- {
		if cmp(s[i], s[i - 1]) < 0 {
			return false
		}
	}
	return true
}

pub fn max[E](s []E) E {
	if s.len == 0 {
		panic('slices.Max: empty list')
	}
	mut m := s[0]
	for x in s[1..] {
		if x > m {
			m = x
		}
	}
	return m
}

pub fn min[E](s []E) E {
	if s.len == 0 {
		panic('slices.Min: empty list')
	}
	mut m := s[0]
	for x in s[1..] {
		if x < m {
			m = x
		}
	}
	return m
}

pub fn max_func[E](s []E, cmp fn (E, E) int) E {
	if s.len == 0 {
		panic('slices.MaxFunc: empty list')
	}
	mut m := s[0]
	for x in s[1..] {
		if cmp(x, m) > 0 {
			m = x
		}
	}
	return m
}

pub fn min_func[E](s []E, cmp fn (E, E) int) E {
	if s.len == 0 {
		panic('slices.MinFunc: empty list')
	}
	mut m := s[0]
	for x in s[1..] {
		if cmp(x, m) < 0 {
			m = x
		}
	}
	return m
}

pub fn compact[E](s []E) []E {
	mut out := []E{cap: s.len}
	for i, x in s {
		if i == 0 || x != s[i - 1] {
			out << x
		}
	}
	return out
}

pub fn concat[E](ss ...[]E) []E {
	mut out := []E{}
	for s in ss {
		out << s
	}
	return out
}

pub fn delete_func[E](s []E, del fn (E) bool) []E {
	mut out := []E{cap: s.len}
	for x in s {
		if !del(x) {
			out << x
		}
	}
	return out
}

pub fn is_sorted[E](s []E) bool {
	for i in 1 .. s.len {
		if s[i] < s[i - 1] {
			return false
		}
	}
	return true
}

// sorted is slices.Sorted over an iterator that go2v lowers to an array
// (maps.Keys / maps.Values).
pub fn sorted[E](s []E) []E {
	mut c := s.clone()
	sort_(mut c)
	return c
}

// collect is slices.Collect over a lowered iterator.
pub fn collect[E](s []E) []E {
	return s.clone()
}

// compare mirrors slices.Compare.
pub fn compare[E](a []E, b []E) int {
	n := if a.len < b.len { a.len } else { b.len }
	for i in 0 .. n {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if a.len < b.len {
		return -1
	}
	if a.len > b.len {
		return 1
	}
	return 0
}

// chunk is slices.Chunk (iter.Seq is lowered to a slice): views of s of
// up to n elements each.
pub fn chunk[E](s []E, n int) [][]E {
	if n < 1 {
		panic('cannot be less than 1')
	}
	mut out := [][]E{}
	for i := 0; i < s.len; i += n {
		end := if i + n < s.len { i + n } else { s.len }
		out << s[i..end]
	}
	return out
}

// values is slices.Values (iter.Seq lowers to a slice).
pub fn values[E](s []E) []E {
	return s.clone()
}

// backward is slices.Backward: an iter.Seq2 push iterator.
pub fn backward[E](s []E) fn (fn (int, E) bool) {
	return fn [s] [E](yield fn (int, E) bool) {
		for i := s.len - 1; i >= 0; i-- {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

// clip is slices.Clip: appending to the result never overwrites s.
pub fn clip[E](s []E) []E {
	return s.clone()
}

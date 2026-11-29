// Shim for Go's bytes package functions (bytes.Buffer maps to strings.Builder).
module go_bytes

pub fn has_prefix(s []u8, prefix []u8) bool {
	return s.len >= prefix.len && s[..prefix.len] == prefix
}

pub fn has_suffix(s []u8, suffix []u8) bool {
	return s.len >= suffix.len && s[s.len - suffix.len..] == suffix
}

// clone mirrors bytes.Clone.
pub fn clone(b []u8) []u8 {
	mut out := []u8{len: b.len}
	for i in 0 .. b.len {
		out[i] = b[i]
	}
	return out
}

// BytesReader mirrors bytes.Reader (Read for the go_io.Reader shim
// interface; Seek-adjacent methods are not modelled).
pub struct BytesReader {
	b []u8
mut:
	i int
}

pub fn new_reader(b []u8) &BytesReader {
	return &BytesReader{b: b}
}

pub fn (mut r BytesReader) read(mut p []u8) !int {
	if r.i >= r.b.len {
		return error('EOF')
	}
	if p.len == 0 {
		return 0
	}
	mut n := 0
	for n < p.len && r.i < r.b.len {
		p[n] = r.b[r.i]
		r.i++
		n++
	}
	return n
}

// repeat mirrors bytes.Repeat.
pub fn repeat(b []u8, count int) []u8 {
	if count <= 0 || b.len == 0 {
		return []u8{}
	}
	mut out := []u8{len: b.len * count}
	for i in 0 .. count {
		for j in 0 .. b.len {
			out[i * b.len + j] = b[j]
		}
	}
	return out
}

pub fn equal(a []u8, b []u8) bool {
	return a == b
}

pub fn compare(a []u8, b []u8) int {
	n := if a.len < b.len { a.len } else { b.len }
	for i in 0 .. n {
		if a[i] != b[i] {
			return if a[i] < b[i] { -1 } else { 1 }
		}
	}
	if a.len == b.len {
		return 0
	}
	return if a.len < b.len { -1 } else { 1 }
}

pub fn index_byte(b []u8, c u8) int {
	for i, x in b {
		if x == c {
			return i
		}
	}
	return -1
}

pub fn last_index_byte(s []u8, c u8) int {
	for i := s.len - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

pub fn index(s []u8, sep []u8) int {
	if sep.len == 0 {
		return 0
	}
	for i := 0; i + sep.len <= s.len; i++ {
		if s[i..i + sep.len] == sep {
			return i
		}
	}
	return -1
}

pub fn contains(b []u8, subslice []u8) bool {
	return index(b, subslice) >= 0
}

pub fn trim_space(s []u8) []u8 {
	return s.bytestr().trim_space().bytes()
}

pub fn trim_right(s []u8, cutset string) []u8 {
	mut n := s.len
	for n > 0 && cutset.contains_u8(s[n - 1]) {
		n--
	}
	return s[..n]
}

pub fn trim_left(s []u8, cutset string) []u8 {
	mut i := 0
	for i < s.len && cutset.contains_u8(s[i]) {
		i++
	}
	return s[i..]
}

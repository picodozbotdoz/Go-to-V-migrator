// Runtime support shared by all go2v-generated modules.
module go2v

// Any is Go's empty interface (`any` / `interface{}`).
pub interface Any {}

// Nil is the value of a nil `any`. Each translated interface type gets its
// own nil struct; this one serves the empty interface.
pub struct Nil {}

// ikey returns the identity of a pointer or interface value: the pointer
// itself, or the object pointer an interface value holds (the first word of
// V's interface layout). Go compares such map keys by identity too, as long
// as interfaces hold pointers.
pub fn ikey[T](x T) voidptr {
	p := unsafe { &voidptr(voidptr(&x)) }
	return unsafe { *p }
}

// PMap is a Go map whose keys are pointers or interfaces, which V maps
// cannot hold. It is used by reference (&PMap) like a Go map.
@[heap]
pub struct PMap[K, V] {
pub mut:
	keys map[voidptr]K
	vals map[voidptr]V
}

pub fn new_pmap[K, V]() &PMap[K, V] {
	return &PMap[K, V]{}
}

pub fn (m &PMap[K, V]) get(k K, zero V) V {
	return m.vals[ikey(k)] or { zero }
}

pub fn (m &PMap[K, V]) lookup(k K, zero V) (V, bool) {
	if v := m.vals[ikey(k)] {
		return v, true
	}
	return zero, false
}

pub fn (mut m PMap[K, V]) set(k K, v V) {
	p := ikey(k)
	m.keys[p] = k
	m.vals[p] = v
}

pub fn (mut m PMap[K, V]) delete(k K) {
	p := ikey(k)
	m.keys.delete(p)
	m.vals.delete(p)
}

pub fn (m &PMap[K, V]) len() int {
	return m.vals.len
}

pub fn (mut m PMap[K, V]) clear() {
	m.keys.clear()
	m.vals.clear()
}

pub fn pmap_of[K, V](keys []K, vals []V) &PMap[K, V] {
	mut m := &PMap[K, V]{}
	for i, k in keys {
		m.set(k, vals[i])
	}
	return m
}

// Type tests on Any compare type indexes instead of using `is`/`match`:
// V registers T and &T as distinct union members of an empty interface and
// then emits duplicate C fields. Go's *T and T are told apart only by the
// static type the translator asks for.

pub fn is_type[T](x Any) bool {
	return x.type_idx() == typeof[T]().idx
}

// unbox returns the value of dynamic type T held by x.
pub fn unbox[T](x Any) T {
	if x.type_idx() != typeof[T]().idx {
		panic('interface conversion: interface {} is ${x.type_name()}, not ${typeof[T]().name}')
	}
	return unsafe { *(&T(ikey(x))) }
}

// unref returns the pointer of dynamic type &T held by x.
pub fn unref[T](x Any) &T {
	if x.type_idx() != typeof[T]().idx {
		panic('interface conversion: interface {} is ${x.type_name()}, not *${typeof[T]().name}')
	}
	return unsafe { &T(ikey(x)) }
}

// unbox2 returns the value of dynamic type T held by interface value x of
// static interface type I. The caller checks the type first: inside a generic
// function type_idx() of an interface value is not comparable.
pub fn unbox2[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

// unref2 returns the pointer of dynamic type &T held by interface value x.
pub fn unref2[I, T](x I) &T {
	return unsafe { &T(ikey(x)) }
}


// is_error reports whether x holds a V builtin error value.
pub fn is_error(x Any) bool {
	return x is IError
}

// to_error converts x (after is_error) to IError.
pub fn to_error(x Any) IError {
	if x is IError {
		return x
	}
	return IError(none)
}

// StrReader mirrors strings.Reader (byte and rune reading).
@[heap]
pub struct StrReader {
	s string
mut:
	i    int
	prev int = -1
}

pub fn new_str_reader(s string) &StrReader {
	return &StrReader{
		s: s
	}
}

pub fn (mut r StrReader) read_byte() !u8 {
	r.prev = -1
	if r.i >= r.s.len {
		return error('EOF')
	}
	b := r.s[r.i]
	r.i++
	return b
}

pub fn (mut r StrReader) unread_byte() ! {
	if r.i <= 0 {
		return error('strings.Reader.UnreadByte: at beginning of string')
	}
	r.prev = -1
	r.i--
}

pub fn (mut r StrReader) read_rune() !(rune, int) {
	if r.i >= r.s.len {
		r.prev = -1
		return error('EOF')
	}
	r.prev = r.i
	c := r.s[r.i]
	if c < 0x80 {
		r.i++
		return rune(c), 1
	}
	n := utf8_char_len(c)
	if n <= 1 || r.i + n > r.s.len {
		r.i++
		return rune(0xFFFD), 1
	}
	ch := r.s[r.i..r.i + n].runes()[0]
	r.i += n
	return ch, n
}

pub fn (mut r StrReader) unread_rune() ! {
	if r.prev < 0 {
		return error('strings.Reader.UnreadRune: previous operation was not ReadRune')
	}
	r.i = r.prev
	r.prev = -1
}

pub fn (r &StrReader) len() int {
	return r.s.len - r.i
}

// append_int mirrors strconv.AppendInt.
pub fn append_int(dst []u8, i i64, base int) []u8 {
	mut out := dst.clone()
	s := if base == 10 { i.str() } else { format_int_base(i, base) }
	out << s.bytes()
	return out
}

fn format_int_base(i i64, base int) string {
	if i == 0 {
		return '0'
	}
	digits := '0123456789abcdefghijklmnopqrstuvwxyz'
	mut neg := i < 0
	mut u := if neg { u64(-i) } else { u64(i) }
	mut b := []u8{}
	for u > 0 {
		b << digits[int(u % u64(base))]
		u /= u64(base)
	}
	if neg {
		b << `-`
	}
	b.reverse_in_place()
	return b.bytestr()
}

// unquote_char mirrors strconv.UnquoteChar.
pub fn unquote_char(s string, quote u8) !(rune, bool, string) {
	if s.len == 0 {
		return error('invalid syntax')
	}
	c := s[0]
	if c == quote && (quote == `'` || quote == `"`) {
		return error('invalid syntax')
	}
	if c >= 0x80 {
		r := s.runes()[0]
		n := utf8_char_len(c)
		return r, true, s[n..]
	}
	if c != `\\` {
		return rune(c), false, s[1..]
	}
	if s.len <= 1 {
		return error('invalid syntax')
	}
	e := s[1]
	mut rest := s[2..]
	match e {
		`a` { return rune(7), false, rest }
		`b` { return rune(8), false, rest }
		`f` { return rune(12), false, rest }
		`n` { return rune(10), false, rest }
		`r` { return rune(13), false, rest }
		`t` { return rune(9), false, rest }
		`v` { return rune(11), false, rest }
		`x`, `u`, `U` {
			n := if e == `x` { 2 } else if e == `u` { 4 } else { 8 }
			if rest.len < n {
				return error('invalid syntax')
			}
			mut v := u32(0)
			for j in 0 .. n {
				d := hex_val(rest[j]) or { return error('invalid syntax') }
				v = v * 16 + d
			}
			rest = rest[n..]
			if e == `x` {
				return rune(v), false, rest
			}
			if v > 0x10FFFF {
				return error('invalid syntax')
			}
			return rune(v), true, rest
		}
		`0`, `1`, `2`, `3`, `4`, `5`, `6`, `7` {
			mut v := u32(e - `0`)
			if rest.len < 2 {
				return error('invalid syntax')
			}
			for j in 0 .. 2 {
				d := u32(rest[j]) - u32(`0`)
				if d > 7 {
					return error('invalid syntax')
				}
				v = v * 8 + d
			}
			if v > 255 {
				return error('invalid syntax')
			}
			return rune(v), false, rest[2..]
		}
		`\\` { return rune(`\\`), false, rest }
		`'`, `"` {
			if e != quote {
				return error('invalid syntax')
			}
			return rune(e), false, rest
		}
		else { return error('invalid syntax') }
	}
}

fn hex_val(c u8) ?u32 {
	if c >= `0` && c <= `9` {
		return u32(c - `0`)
	}
	if c >= `a` && c <= `f` {
		return u32(c - `a` + 10)
	}
	if c >= `A` && c <= `F` {
		return u32(c - `A` + 10)
	}
	return none
}

// new_val heap-allocates a copy of v (Go's new(T) for non-struct T).
pub fn new_val[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

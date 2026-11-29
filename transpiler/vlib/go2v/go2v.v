// Runtime support shared by all go2v-generated modules.
module go2v

import strings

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

// mkey is the PMap key of x: field values for structs, identity otherwise.
pub fn mkey[T](x T) string {
	$if T is $struct {
		mut s := ''
		$for f in T.fields {
			fv := x.$(f.name)
			s += '${fv}' + '\x1f'
		}
		return s
	} $else $if T is string {
		return x
	} $else $if T is $int {
		return '${x}'
	} $else $if T is $float {
		return '${x}'
	} $else $if T is bool {
		return '${x}'
	} $else {
		return u64(ikey(x)).str()
	}
}

// PMap is a Go map whose keys are pointers or interfaces, which V maps
// cannot hold. It is used by reference (&PMap) like a Go map.
@[heap]
pub struct PMap[K, V] {
pub mut:
	keys map[string]K
	vals map[string]V
}

pub fn new_pmap[K, V]() &PMap[K, V] {
	return &PMap[K, V]{}
}

pub fn (m &PMap[K, V]) get(k K, zero V) V {
	if isnil(m) {
		return zero
	}
	p := mkey(k)
	if p in m.vals {
		return m.vals[p]
	}
	return zero
}

pub fn (m &PMap[K, V]) lookup(k K, zero V) (V, bool) {
	if isnil(m) {
		return zero, false
	}
	p := mkey(k)
	if v := m.vals[p] {
		return v, true
	}
	return zero, false
}

pub fn (mut m PMap[K, V]) set(k K, v V) {
	p := mkey(k)
	m.keys[p] = k
	m.vals[p] = v
}

pub fn (mut m PMap[K, V]) delete(k K) {
	if isnil(m) {
		return
	}
	p := mkey(k)
	m.keys.delete(p)
	m.vals.delete(p)
}

pub fn (m &PMap[K, V]) len() int {
	if isnil(m) {
		return 0
	}
	return m.vals.len
}

// rvals returns the values map for ranging (empty for a nil map).
pub fn (m &PMap[K, V]) rvals() map[string]V {
	if isnil(m) {
		return map[string]V{}
	}
	return m.vals
}

pub fn (mut m PMap[K, V]) clear() {
	if isnil(m) {
		return
	}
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
	p := ikey(x)
	r := unsafe { &T(p) }
	return *r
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
		`a` {
			return rune(7), false, rest
		}
		`b` {
			return rune(8), false, rest
		}
		`f` {
			return rune(12), false, rest
		}
		`n` {
			return rune(10), false, rest
		}
		`r` {
			return rune(13), false, rest
		}
		`t` {
			return rune(9), false, rest
		}
		`v` {
			return rune(11), false, rest
		}
		`x`, `u`, `U` {
			n := if e == `x` {
				2
			} else if e == `u` {
				4
			} else {
				8
			}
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
		`\\` {
			return rune(`\\`), false, rest
		}
		`'`, `"` {
			if e != quote {
				return error('invalid syntax')
			}
			return rune(e), false, rest
		}
		else {
			return error('invalid syntax')
		}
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

// sprintf is a run-time fmt.Sprintf for format strings that are not known
// at translation time. It handles basic dynamic types; other values print
// as their V string form when possible.
pub fn sprintf(format string, args []Any) string {
	mut b := []u8{}
	mut ai := 0
	mut i := 0
	for i < format.len {
		c := format[i]
		if c != `%` {
			b << c
			i++
			continue
		}
		i++
		if i >= format.len {
			b << '%!(NOVERB)'.bytes()
			break
		}
		mut minus := false
		mut zero := false
		mut plus := false
		for i < format.len && format[i] in [`-`, `0`, `+`, `#`, ` `] {
			match format[i] {
				`-` { minus = true }
				`0` { zero = true }
				`+` { plus = true }
				else {}
			}

			i++
		}
		mut width := 0
		for i < format.len && format[i] >= `0` && format[i] <= `9` {
			width = width * 10 + int(format[i] - `0`)
			i++
		}
		mut prec := -1
		if i < format.len && format[i] == `.` {
			i++
			prec = 0
			for i < format.len && format[i] >= `0` && format[i] <= `9` {
				prec = prec * 10 + int(format[i] - `0`)
				i++
			}
		}
		if i >= format.len {
			b << '%!(NOVERB)'.bytes()
			break
		}
		verb := format[i]
		i++
		if verb == `%` {
			b << `%`
			continue
		}
		if ai >= args.len {
			b << '%!'.bytes()
			b << verb
			b << '(MISSING)'.bytes()
			continue
		}
		mut s := fmt_arg(args[ai], verb, plus, prec)
		ai++
		if s.len < width {
			pad := if zero && !minus { '0' } else { ' ' }
			if minus {
				s = s + ' '.repeat(width - s.len)
			} else {
				s = pad.repeat(width - s.len) + s
			}
		}
		b << s.bytes()
	}
	if ai < args.len {
		b << '%!(EXTRA '.bytes()
		for j in ai .. args.len {
			if j > ai {
				b << ', '.bytes()
			}
			b << fmt_arg(args[j], `v`, false, -1).bytes()
		}
		b << `)`
	}
	return b.bytestr()
}

fn fmt_int(v i64, verb u8, plus bool) string {
	return match verb {
		`x` {
			'${v:x}'
		}
		`X` {
			'${v:X}'
		}
		`o` {
			'${v:o}'
		}
		`b` {
			'${v:b}'
		}
		`c` {
			rune(v).str()
		}
		`q` {
			"'" + rune(v).str() + "'"
		}
		`U` {
			'U+' + '${v:04X}'
		}
		else {
			if plus && v >= 0 {
				'+' + v.str()
			} else {
				v.str()
			}
		}
	}
}

fn fmt_arg(a Any, verb u8, plus bool, prec int) string {
	if a.type_idx() == typeof[Nil]().idx {
		return '<nil>'
	}
	if a.type_idx() == typeof[string]().idx {
		mut s := unbox2[Any, string](a)
		if prec >= 0 && prec < s.len {
			s = s[..prec]
		}
		if verb == `q` {
			return '"' + s.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n') + '"'
		}
		if verb == `x` {
			return s.bytes().hex()
		}
		return s
	}
	if a.type_idx() == typeof[int]().idx {
		return fmt_int(i64(unbox2[Any, int](a)), verb, plus)
	}
	if a.type_idx() == typeof[i64]().idx {
		return fmt_int(unbox2[Any, i64](a), verb, plus)
	}
	if a.type_idx() == typeof[u64]().idx {
		return fmt_int(i64(unbox2[Any, u64](a)), verb, plus)
	}
	if a.type_idx() == typeof[rune]().idx {
		return fmt_int(i64(unbox2[Any, rune](a)), verb, plus)
	}
	if a.type_idx() == typeof[u8]().idx {
		return fmt_int(i64(unbox2[Any, u8](a)), verb, plus)
	}
	if a.type_idx() == typeof[bool]().idx {
		return unbox2[Any, bool](a).str()
	}
	if a.type_idx() == typeof[f64]().idx {
		f := unbox2[Any, f64](a)
		if prec >= 0 {
			return strconv_f(f, prec)
		}
		return f.str()
	}
	if is_error(a) {
		return to_error(a).msg()
	}
	return '%!' + verb.ascii_str() + '(?)'
}

fn strconv_f(f f64, prec int) string {
	mut p := f64(1)
	for _ in 0 .. prec {
		p *= 10
	}
	s := (f64(i64(f * p + if f < 0 { -0.5 } else { 0.5 })) / p).str()
	return s
}

// caller mirrors runtime.Caller (no stack information in V).
pub fn caller(skip int) (u64, string, int, bool) {
	return 0, '', 0, false
}

// str_compare mirrors strings.Compare.
pub fn str_compare(a string, b string) int {
	if a == b {
		return 0
	}
	return if a < b { -1 } else { 1 }
}

// last_index_any mirrors strings.LastIndexAny.
pub fn last_index_any(s string, chars string) int {
	rs := chars.runes()
	mut i := s.len
	for i > 0 {
		i--
		if s[i] < 0x80 {
			if rune(s[i]) in rs {
				return i
			}
			continue
		}
		mut j := i
		for j > 0 && s[j] & 0xC0 == 0x80 {
			j--
		}
		if s[j..i + 1].runes()[0] in rs {
			return j
		}
		i = j
	}
	return -1
}

// search mirrors sort.Search.
pub fn search(n int, f fn (int) bool) int {
	mut i, mut j := 0, n
	for i < j {
		h := int(u32(i + j) >> 1)
		if !f(h) {
			i = h + 1
		} else {
			j = h
		}
	}
	return i
}

// is_graphic approximates unicode.IsGraphic.
pub fn is_graphic(r rune) bool {
	if r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return false
	}
	return r <= 0x10FFFF && !(r >= 0xD800 && r <= 0xDFFF)
}

// FnVal holds a function value stored in an interface.
pub struct FnVal {
pub:
	p voidptr
}

// nil_pmap returns a nil map (reads see an empty map, like Go).
pub fn nil_pmap[K, V]() &PMap[K, V] {
	return unsafe { nil }
}

// new_buffer_string mirrors bytes.NewBufferString.
pub fn new_buffer_string(s string) &strings.Builder {
	mut b := strings.new_builder(s.len)
	b.write_string(s)
	return new_val[strings.Builder](b)
}

// cp returns a copy of x (an rvalue), so boxing it does not move x to the heap.
@[inline]
pub fn cp[T](x T) T {
	return x
}

// unbox_str is unbox2 for named string types (V mis-casts &Alias(voidptr)).
pub fn unbox_str[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

// same is Go == on a comparable type parameter: identity for pointers and
// interfaces (V would compare pointees), value equality otherwise.
pub fn same[T](pa voidptr, pb voidptr) bool {
	a := unsafe { *(&T(pa)) }
	b := unsafe { *(&T(pb)) }
	$if T is $interface {
		return a.type_idx() == b.type_idx() && ikey(a) == ikey(b)
	} $else $if T is $pointer {
		return voidptr(a) == voidptr(b)
	} $else {
		return a == b
	}
}

// ---- Go embed.FS / io/fs runtime support ----

// GoEmbedFS is Go's embed.FS: each embedded file's slash path mapped to its
// content. (The embed.FS type maps to this; //go:embed directives are
// expected to populate the map.)
pub struct GoEmbedFS {
pub mut:
	files map[string]string
}

// embed_read_dir is io/fs.ReadDir on an embed.FS: the sorted child names of
// a directory (files and subdirectories, one level), an error when the
// directory does not exist.
pub fn embed_read_dir(f GoEmbedFS, dir string) ![]string {
	d := dir.trim_string_right('/')
	mut children := map[string]bool{}
	mut found := false
	for key in f.files.keys() {
		if d != '' && key != d && !key.starts_with(d + '/') {
			continue
		}
		found = true
		rest := if d == '' { key } else { key[(d.len + 1)..] }
		if rest == '' {
			continue
		}
		children[rest.split('/')[0]] = true
	}
	if !found {
		return error('open ' + dir + ': no such file or directory')
	}
	mut names := []string{}
	for c in children.keys() {
		names << c
	}
	names.sort()
	return names
}

// embed_read_file is io/fs.ReadFile on an embed.FS.
pub fn embed_read_file(f GoEmbedFS, name string) ![]u8 {
	v := f.files[name] or { return error('open ' + name + ': no such file or directory') }
	return v.bytes()
}

// embed_stat is io/fs.Stat on an embed.FS, reduced to existence (Go's
// FileInfo has no V representation yet).
pub fn embed_stat(f GoEmbedFS, name string) !bool {
	d := name.trim_string_right('/')
	if d == '' {
		if f.files.len > 0 {
			return true
		}
	} else if d in f.files {
		return true
	} else {
		for key in f.files.keys() {
			if key.starts_with(d + '/') {
				return true
			}
		}
	}
	return error('stat ' + name + ': no such file or directory')
}

// GoReplacer is Go's strings.Replacer: pairs is the flat old/new sequence
// NewReplacer was called with. replace applies the pairs sequentially, which
// matches Go's single pass as long as an earlier replacement does not
// contain a later pattern (true for go2v's own uses).
pub struct GoReplacer {
pub mut:
	pairs []string
}

// new_replacer is strings.NewReplacer(old1, new1, ...).
pub fn new_replacer(pairs ...string) &GoReplacer {
	return &GoReplacer{
		pairs: pairs.clone()
	}
}

// replace is strings.Replacer.Replace.
pub fn (r &GoReplacer) replace(s string) string {
	return s.replace_each(r.pairs)
}

// chsend performs a Go channel send: `ch <- v` panics with
// "send on closed channel" when ch is closed. V's send operator silently
// drops sends on closed channels, which would diverge from Go, so go2v
// lowers send statements to this helper. Select send arms stay inline
// (V's select syntax cannot call helpers) and remain divergent there.
pub fn chsend[T](ch chan T, v T) {
	if ch.closed {
		panic('send on closed channel')
	}
	ch <- v
}

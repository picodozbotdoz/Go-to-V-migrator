// Shim for Go's bytes package functions (bytes.Buffer maps to strings.Builder).
module go_bytes

import go2v
import go_io
import strings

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

// Reader mirrors bytes.Reader.
pub struct Reader {
mut:
	b         []u8
	i         i64
	prev_rune int = -1
}

pub fn new_reader(b []u8) &Reader {
	return &Reader{
		b: b
	}
}

pub fn (r &Reader) len() int {
	if r.i >= r.b.len {
		return 0
	}
	return int(i64(r.b.len) - r.i)
}

pub fn (r &Reader) size() i64 {
	return r.b.len
}

pub fn (mut r Reader) read(mut p []u8) !int {
	if r.i >= r.b.len {
		return go_io.eof
	}
	r.prev_rune = -1
	mut n := 0
	for n < p.len && r.i < r.b.len {
		p[n] = r.b[r.i]
		r.i++
		n++
	}
	return n
}

pub fn (mut r Reader) read_at(mut p []u8, off i64) !int {
	if off < 0 {
		return error('bytes.Reader.ReadAt: negative offset')
	}
	if off >= r.b.len {
		return go_io.eof
	}
	mut n := 0
	for n < p.len && off + n < r.b.len {
		p[n] = r.b[off + n]
		n++
	}
	if n < p.len {
		return go2v.partial([go2v.pany(n)], go_io.eof)
	}
	return n
}

pub fn (mut r Reader) read_byte() !u8 {
	r.prev_rune = -1
	if r.i >= r.b.len {
		return go_io.eof
	}
	c := r.b[r.i]
	r.i++
	return c
}

pub fn (mut r Reader) unread_byte() ! {
	if r.i <= 0 {
		return error('bytes.Reader.UnreadByte: at beginning of slice')
	}
	r.prev_rune = -1
	r.i--
}

pub fn (mut r Reader) read_rune() !(rune, int) {
	if r.i >= r.b.len {
		r.prev_rune = -1
		return go_io.eof
	}
	r.prev_rune = int(r.i)
	c := r.b[r.i]
	if c < 0x80 {
		r.i++
		return rune(c), 1
	}
	n := utf8_char_len(c)
	if n <= 1 || r.i + n > r.b.len {
		r.i++
		return rune(0xfffd), 1
	}
	s := r.b[r.i..r.i + n].bytestr()
	r.i += n
	return s.runes()[0], n
}

fn utf8_char_len(b u8) int {
	return int((u32(0xe5000000) >> ((b >> 3) & 0x1e)) & 3) + 1
}

pub fn (mut r Reader) unread_rune() ! {
	if r.i <= 0 {
		return error('bytes.Reader.UnreadRune: at beginning of slice')
	}
	if r.prev_rune < 0 {
		return error('bytes.Reader.UnreadRune: previous operation was not ReadRune')
	}
	r.i = r.prev_rune
	r.prev_rune = -1
}

pub fn (mut r Reader) seek(offset i64, whence int) !i64 {
	r.prev_rune = -1
	abs := match whence {
		go_io.seek_start { offset }
		go_io.seek_current { r.i + offset }
		go_io.seek_end { i64(r.b.len) + offset }
		else { return error('bytes.Reader.Seek: invalid whence') }
	}
	if abs < 0 {
		return error('bytes.Reader.Seek: negative position')
	}
	r.i = abs
	return abs
}

pub fn (mut r Reader) write_to(mut w go_io.Writer) !i64 {
	r.prev_rune = -1
	if r.i >= r.b.len {
		return 0
	}
	n := w.write(r.b[r.i..])!
	r.i += n
	return n
}

pub fn (mut r Reader) reset(b []u8) {
	r.b = b
	r.i = 0
	r.prev_rune = -1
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

// index_rune is bytes.IndexRune (r encoded as UTF-8).
pub fn index_rune(s []u8, r rune) int {
	if r >= 0 && r < 0x80 {
		return index_byte(s, u8(r))
	}
	return index(s, r.str().bytes())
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

// builder_write_to is bytes.Buffer.WriteTo for buffers mapped to
// strings.Builder: it writes the contents and empties the buffer.
pub fn builder_write_to(mut b strings.Builder, w go_io.Writer) !i64 {
	mut ww := w
	if b.len == 0 {
		return 0
	}
	data := b[0..b.len].clone()
	b.clear()
	n := ww.write(data)!
	return n
}

// builder_read_from is bytes.Buffer.ReadFrom: reads r to EOF.
pub fn builder_read_from(mut b strings.Builder, r go_io.Reader) !i64 {
	mut rr := r
	mut buf := []u8{len: 4096}
	mut total := i64(0)
	for {
		n := rr.read(mut buf) or {
			if err.msg() == 'EOF' {
				return total
			}
			return err
		}
		if n > 0 {
			b.write(buf[..n]) or {}
			total += i64(n)
		}
	}
	return total
}

// builder_read_bytes is bytes.Buffer.ReadBytes: consumes up to and
// including delim (io.EOF, after consuming everything, when absent).
pub fn builder_read_bytes(mut b strings.Builder, delim u8) ![]u8 {
	mut i := 0
	for i < b.len && b[i] != delim {
		i++
	}
	if i == b.len {
		b.clear()
		return go_io.eof
	}
	out := b[0..i + 1].clone()
	b.delete_many(0, i + 1)
	return out
}

pub fn builder_read_string(mut b strings.Builder, delim u8) !string {
	return builder_read_bytes(mut b, delim)!.bytestr()
}

// builder_read is bytes.Buffer.Read.
pub fn builder_read(mut b strings.Builder, mut p []u8) !int {
	if b.len == 0 {
		if p.len == 0 {
			return 0
		}
		return go_io.eof
	}
	n := if p.len < b.len { p.len } else { b.len }
	for i in 0 .. n {
		p[i] = b[i]
	}
	b.delete_many(0, n)
	return n
}

pub fn builder_read_byte(mut b strings.Builder) !u8 {
	if b.len == 0 {
		return go_io.eof
	}
	c := b[0]
	b.delete(0)
	return c
}

pub fn new_buffer(b []u8) &strings.Builder {
	return go2v.new_buffer(b)
}

pub fn contains_any(b []u8, chars string) bool {
	return index_any(b, chars) >= 0
}

pub fn contains_rune(b []u8, r rune) bool {
	return b.bytestr().contains(r.str())
}

pub fn count(s []u8, sep []u8) int {
	if sep.len == 0 {
		return s.bytestr().runes().len + 1
	}
	return s.bytestr().count(sep.bytestr())
}

pub fn cut(s []u8, sep []u8) ([]u8, []u8, bool) {
	i := index(s, sep)
	if i >= 0 {
		return s[..i], s[i + sep.len..], true
	}
	return s, []u8{}, false
}

pub fn equal_fold(s []u8, t []u8) bool {
	return s.bytestr().to_lower() == t.bytestr().to_lower()
}

pub fn fields(s []u8) [][]u8 {
	mut out := [][]u8{}
	mut i := 0
	for i < s.len {
		for i < s.len && s[i] in [` `, `\t`, `\n`, `\r`, `\v`, `\f`] {
			i++
		}
		st := i
		for i < s.len && s[i] !in [` `, `\t`, `\n`, `\r`, `\v`, `\f`] {
			i++
		}
		if i > st {
			out << s[st..i]
		}
	}
	return out
}

pub fn index_any(s []u8, chars string) int {
	mut off := 0
	for r in s.bytestr().runes() {
		if chars.contains(r.str()) {
			return off
		}
		off += r.length_in_bytes()
	}
	return -1
}

pub fn join(s [][]u8, sep []u8) []u8 {
	mut out := []u8{}
	for i, p in s {
		if i > 0 {
			out << sep
		}
		out << p
	}
	return out
}

pub fn last_index(s []u8, sep []u8) int {
	if sep.len == 0 {
		return s.len
	}
	for i := s.len - sep.len; i >= 0; i-- {
		if equal(s[i..i + sep.len], sep) {
			return i
		}
	}
	return -1
}

pub fn replace(s []u8, old []u8, new_ []u8, n int) []u8 {
	mut out := []u8{}
	mut rest := unsafe { s }
	mut k := 0
	for (n < 0 || k < n) && old.len > 0 {
		i := index(rest, old)
		if i < 0 {
			break
		}
		out << rest[..i]
		out << new_
		rest = rest[i + old.len..]
		k++
	}
	out << rest
	return out
}

pub fn split_n(s []u8, sep []u8, n int) [][]u8 {
	if n == 0 {
		return [][]u8{}
	}
	mut out := [][]u8{}
	mut rest := unsafe { s }
	for n < 0 || out.len < n - 1 {
		i := index(rest, sep)
		if i < 0 || sep.len == 0 {
			break
		}
		out << rest[..i]
		rest = rest[i + sep.len..]
	}
	out << rest
	return out
}

pub fn split(s []u8, sep []u8) [][]u8 {
	return split_n(s, sep, -1)
}

pub fn trim(s []u8, cutset string) []u8 {
	return trim_right(trim_left(s, cutset), cutset)
}

pub fn trim_prefix(s []u8, prefix []u8) []u8 {
	if has_prefix(s, prefix) {
		return s[prefix.len..]
	}
	return s
}

fn last_rune_start(s []u8, end int) int {
	mut i := end - 1
	for i > 0 && s[i] & 0xc0 == 0x80 && end - i < 4 {
		i--
	}
	return i
}

// index_func mirrors bytes.IndexFunc.
pub fn index_func(s []u8, f fn (rune) bool) int {
	mut i := 0
	for i < s.len {
		n := utf8_char_len(s[i])
		w := if n < 1 || i + n > s.len { 1 } else { n }
		r := if w == 1 { rune(s[i]) } else { s[i..i + w].bytestr().runes()[0] }
		if f(r) {
			return i
		}
		i += w
	}
	return -1
}

// trim_left_func mirrors bytes.TrimLeftFunc.
pub fn trim_left_func(s []u8, f fn (rune) bool) []u8 {
	i := index_func(s, fn [f] (r rune) bool {
		return !f(r)
	})
	if i < 0 {
		return []u8{}
	}
	return s[i..]
}

// trim_right_func mirrors bytes.TrimRightFunc.
pub fn trim_right_func(s []u8, f fn (rune) bool) []u8 {
	mut end := s.len
	for end > 0 {
		st := last_rune_start(s, end)
		r := s[st..end].bytestr().runes()[0]
		if !f(r) {
			break
		}
		end = st
	}
	return s[..end]
}

// trim_func mirrors bytes.TrimFunc.
pub fn trim_func(s []u8, f fn (rune) bool) []u8 {
	return trim_right_func(trim_left_func(s, f), f)
}

pub fn to_upper(s []u8) []u8 {
	return s.bytestr().to_upper().bytes()
}

pub fn to_lower(s []u8) []u8 {
	return s.bytestr().to_lower().bytes()
}

// builder_next is bytes.Buffer.Next: the next n bytes, consumed.
pub fn builder_next(mut b strings.Builder, n int) []u8 {
	m := if n > b.len { b.len } else { n }
	out := b[0..m].clone()
	b.delete_many(0, m)
	return out
}

// split_seq is bytes.SplitSeq (iter.Seq lowers to a slice).
pub fn split_seq(s []u8, sep []u8) [][]u8 {
	return split(s, sep)
}

pub fn trim_suffix(s []u8, suffix []u8) []u8 {
	if s.len >= suffix.len && s[s.len - suffix.len..] == suffix {
		return s[..s.len - suffix.len]
	}
	return s
}

pub fn runes(s []u8) []rune {
	return s.bytestr().runes()
}

pub fn replace_all(s []u8, old []u8, new_ []u8) []u8 {
	return replace(s, old, new_, -1)
}

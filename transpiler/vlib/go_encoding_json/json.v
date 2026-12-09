// Shim for Go's encoding/json. Static types are encoded and decoded by
// code go2v generates per type (go2v_jenc / go2v_jdec methods and helper
// functions, see transpiler/json.go); this module holds the shared
// runtime: a parser that reproduces Go's syntax errors, the JVal tree it
// builds, Go's string/float encodings, dynamic encoding of `any` values,
// Indent/Compact, Encoder/Decoder and the error types.
module go_encoding_json

import strings
import encoding.base64
import go2v
import go_io
import go_reflect

// ---- values ----

pub enum Kind {
	null
	bool_
	number
	string_
	array
	object
}

pub struct JVal {
pub:
	kind Kind
	b    bool
	s    string // string value, or the number literal
	arr  []JVal
	keys []string
	vals []JVal
	// the value's source text is src[start..end]: the parser shares one
	// source string instead of copying every subtree's text (see raw())
	src   string
	start int
	end   int
}

// raw is the value's source text.
pub fn (j &JVal) raw() string {
	return j.src[j.start..j.end]
}

// Go2vJson is implemented by every type go2v generates JSON code for, so
// values inside `any` encode through their static encoder.
pub interface Go2vJson {
	go2v_jenc(mut b strings.Builder, mut st EncState) !
}

// Marshaler and Unmarshaler mirror encoding/json's interfaces.
pub interface Marshaler {
	marshal_json() ![]u8
}

pub interface Unmarshaler {
mut:
	unmarshal_json(data []u8) !
}

pub struct EncState {
pub mut:
	html   bool = true
	depth  int
}

// ---- errors ----

pub struct SyntaxError {
	Error
pub:
	msg_   string
	offset i64
}

pub fn (e &SyntaxError) msg() string {
	return e.msg_
}

pub struct UnmarshalTypeError {
	Error
pub:
	value     string
	type_name string // set by go2v's decoders
	type_     go_reflect.Type = go_reflect.Type(unsafe { nil }) // set by translated code
	offset    i64
	struct_ string
	field   string
}

pub fn (e &UnmarshalTypeError) msg() string {
	tn := if e.type_name != '' || go2v.ikey(e.type_) == unsafe { nil } { e.type_name } else { e.type_.str() }
	if e.struct_ != '' || e.field != '' {
		return 'json: cannot unmarshal ' + e.value + ' into Go struct field ' + e.struct_ + '.' +
			e.field + ' of type ' + tn
	}
	return 'json: cannot unmarshal ' + e.value + ' into Go value of type ' + tn
}

pub struct UnsupportedValueError {
	Error
pub:
	str_ string
}

pub fn (e &UnsupportedValueError) msg() string {
	return 'json: unsupported value: ' + e.str_
}

pub struct UnsupportedTypeError {
	Error
pub:
	type_ string
}

pub fn (e &UnsupportedTypeError) msg() string {
	return 'json: unsupported type: ' + e.type_
}

pub struct MarshalerError {
	Error
pub:
	type_name string // set by go2v's generated encoders
	type_     go_reflect.Type = go_reflect.Type(unsafe { nil }) // set by translated code
	err_      IError
	source    string
}

pub fn (e &MarshalerError) msg() string {
	src := if e.source == '' { 'MarshalJSON' } else { e.source }
	tn := if e.type_name != '' || go2v.ikey(e.type_) == unsafe { nil } { e.type_name } else { e.type_.str() }
	return 'json: error calling ' + src + ' for type ' + tn + ': ' + e.err_.msg()
}

pub fn (e &MarshalerError) unwrap1() IError {
	return e.err_
}

pub struct InvalidUnmarshalError {
	Error
pub:
	type_ string
}

pub fn (e &InvalidUnmarshalError) msg() string {
	if e.type_ == '' {
		return 'json: Unmarshal(nil)'
	}
	if !e.type_.starts_with('*') {
		return 'json: Unmarshal(non-pointer ' + e.type_ + ')'
	}
	return 'json: Unmarshal(nil ' + e.type_ + ')'
}

// ---- parser ----

struct Parser {
	src string
mut:
	pos int
}

fn quote_char(c u8) string {
	if c == `'` {
		return "'\\''"
	}
	if c == `"` {
		return '\'"\''
	}
	if c >= 0x20 && c < 0x7f {
		return "'" + c.ascii_str() + "'"
	}
	q := match c {
		`\n` { '\\n' }
		`\r` { '\\r' }
		`\t` { '\\t' }
		`\b` { '\\b' }
		`\f` { '\\f' }
		0x07 { '\\a' }
		0x0b { '\\v' }
		else { '\\x' + '${c:02x}' }
	}
	return "'" + q + "'"
}

fn (p &Parser) char_at_err(context string) IError {
	if p.pos >= p.src.len {
		return IError(&SyntaxError{
			msg_:   'unexpected end of JSON input'
			offset: i64(p.src.len)
		})
	}
	c := p.src[p.pos]
	// Go reports a multi-byte character as the decoded rune
	if c >= 0x80 {
		r := p.src[p.pos..].runes()
		if r.len > 0 {
			return IError(&SyntaxError{
				msg_:   "invalid character '" + r[0].str() + "' " + context
				offset: i64(p.pos + 1)
			})
		}
	}
	return IError(&SyntaxError{
		msg_:   'invalid character ' + quote_char(c) + ' ' + context
		offset: i64(p.pos + 1)
	})
}

fn is_space(c u8) bool {
	return c == ` ` || c == `\t` || c == `\n` || c == `\r`
}

fn (mut p Parser) skip_ws() {
	for p.pos < p.src.len && is_space(p.src[p.pos]) {
		p.pos++
	}
}

fn (mut p Parser) value() !JVal {
	p.skip_ws()
	if p.pos >= p.src.len {
		return p.char_at_err('looking for beginning of value')
	}
	start := p.pos
	c := p.src[p.pos]
	match c {
		`{` {
			p.pos++
			p.skip_ws()
			if p.pos < p.src.len && p.src[p.pos] == `}` {
				p.pos++
				return JVal{
					kind:  .object
					src:   p.src
					start: start
					end:   p.pos
				}
			}
			mut keys := []string{}
			mut vals := []JVal{}
			for {
				p.skip_ws()
				if p.pos >= p.src.len || p.src[p.pos] != `"` {
					return p.char_at_err('looking for beginning of object key string')
				}
				k := p.str_lit()!
				p.skip_ws()
				if p.pos >= p.src.len || p.src[p.pos] != `:` {
					return p.char_at_err('after object key')
				}
				p.pos++
				v := p.value()!
				keys << k
				vals << v
				p.skip_ws()
				if p.pos >= p.src.len {
					return p.char_at_err('')
				}
				if p.src[p.pos] == `,` {
					p.pos++
					continue
				}
				if p.src[p.pos] == `}` {
					p.pos++
					break
				}
				return p.char_at_err('after object key:value pair')
			}
			return JVal{
				kind:  .object
				keys:  keys
				vals:  vals
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		`[` {
			p.pos++
			p.skip_ws()
			if p.pos < p.src.len && p.src[p.pos] == `]` {
				p.pos++
				return JVal{
					kind:  .array
					src:   p.src
					start: start
					end:   p.pos
				}
			}
			mut arr := []JVal{}
			for {
				arr << p.value()!
				p.skip_ws()
				if p.pos >= p.src.len {
					return p.char_at_err('')
				}
				if p.src[p.pos] == `,` {
					p.pos++
					continue
				}
				if p.src[p.pos] == `]` {
					p.pos++
					break
				}
				return p.char_at_err('after array element')
			}
			return JVal{
				kind:  .array
				arr:   arr
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		`"` {
			s := p.str_lit()!
			return JVal{
				kind:  .string_
				s:     s
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		`t` {
			p.literal('true')!
			return JVal{
				kind:  .bool_
				b:     true
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		`f` {
			p.literal('false')!
			return JVal{
				kind:  .bool_
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		`n` {
			p.literal('null')!
			return JVal{
				kind:  .null
				src:   p.src
				start: start
				end:   p.pos
			}
		}
		else {
			if c == `-` || (c >= `0` && c <= `9`) {
				p.number()!
				return JVal{
					kind:  .number
					s:     p.src[start..p.pos]
					src:   p.src
					start: start
					end:   p.pos
				}
			}
			return p.char_at_err('looking for beginning of value')
		}
	}
}

fn (mut p Parser) literal(word string) ! {
	for i in 1 .. word.len {
		p.pos++
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		if p.src[p.pos] != word[i] {
			return p.char_at_err('in literal ' + word + ' (expecting ' + quote_char(word[i]) + ')')
		}
	}
	p.pos++
}

fn is_digit(c u8) bool {
	return c >= `0` && c <= `9`
}

fn (mut p Parser) number() ! {
	if p.src[p.pos] == `-` {
		p.pos++
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		if !is_digit(p.src[p.pos]) {
			return p.char_at_err('in numeric literal')
		}
	}
	if p.src[p.pos] == `0` {
		p.pos++
	} else {
		for p.pos < p.src.len && is_digit(p.src[p.pos]) {
			p.pos++
		}
	}
	if p.pos < p.src.len && p.src[p.pos] == `.` {
		p.pos++
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		if !is_digit(p.src[p.pos]) {
			return p.char_at_err('after decimal point in numeric literal')
		}
		for p.pos < p.src.len && is_digit(p.src[p.pos]) {
			p.pos++
		}
	}
	if p.pos < p.src.len && (p.src[p.pos] == `e` || p.src[p.pos] == `E`) {
		p.pos++
		if p.pos < p.src.len && (p.src[p.pos] == `+` || p.src[p.pos] == `-`) {
			p.pos++
		}
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		if !is_digit(p.src[p.pos]) {
			return p.char_at_err('in exponent of numeric literal')
		}
		for p.pos < p.src.len && is_digit(p.src[p.pos]) {
			p.pos++
		}
	}
}

fn hexval(c u8) int {
	if c >= `0` && c <= `9` {
		return int(c - `0`)
	}
	if c >= `a` && c <= `f` {
		return int(c - `a`) + 10
	}
	if c >= `A` && c <= `F` {
		return int(c - `A`) + 10
	}
	return -1
}

fn (mut p Parser) hex4() !int {
	mut r := 0
	for _ in 0 .. 4 {
		p.pos++
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		h := hexval(p.src[p.pos])
		if h < 0 {
			return p.char_at_err('in \\u hexadecimal character escape')
		}
		r = r * 16 + h
	}
	return r
}

fn utf8_rune(mut out []u8, r_ int) {
	r := if r_ > 0x10ffff || (r_ >= 0xd800 && r_ <= 0xdfff) { 0xfffd } else { r_ }
	out << rune(r).str().bytes()
}

// str_lit parses a string literal at p.pos (the opening quote), decoding
// escapes and replacing invalid UTF-8 with U+FFFD like Go.
fn (mut p Parser) str_lit() !string {
	p.pos++
	// fast path: a plain ASCII literal (no escapes) is one substring
	start := p.pos
	for p.pos < p.src.len {
		c := p.src[p.pos]
		if c == `"` {
			p.pos++
			return p.src[start..p.pos - 1]
		}
		if c < 0x20 || c >= 0x80 || c == `\\` {
			break
		}
		p.pos++
	}
	mut out := []u8{cap: p.pos - start + 16}
	if p.pos > start {
		unsafe { out.push_many(p.src.str + start, p.pos - start) }
	}
	for {
		if p.pos >= p.src.len {
			return p.char_at_err('')
		}
		c := p.src[p.pos]
		if c == `"` {
			p.pos++
			break
		}
		if c < 0x20 {
			return p.char_at_err('in string literal')
		}
		if c == `\\` {
			p.pos++
			if p.pos >= p.src.len {
				return p.char_at_err('')
			}
			e := p.src[p.pos]
			match e {
				`"`, `\\`, `/` {
					out << e
				}
				`b` {
					out << `\b`
				}
				`f` {
					out << `\f`
				}
				`n` {
					out << `\n`
				}
				`r` {
					out << `\r`
				}
				`t` {
					out << `\t`
				}
				`u` {
					mut r := p.hex4()!
					if r >= 0xd800 && r < 0xdc00 {
						// a surrogate pair
						if p.pos + 6 < p.src.len && p.src[p.pos + 1] == `\\` && p.src[p.pos + 2] == `u` {
							save := p.pos
							p.pos += 2
							r2 := p.hex4()!
							if r2 >= 0xdc00 && r2 < 0xe000 {
								r = 0x10000 + ((r - 0xd800) << 10) + (r2 - 0xdc00)
							} else {
								p.pos = save
								r = 0xfffd
							}
						} else {
							r = 0xfffd
						}
					}
					utf8_rune(mut out, r)
				}
				else {
					return p.char_at_err('in string escape code')
				}
			}
			p.pos++
			continue
		}
		if c < 0x80 {
			out << c
			p.pos++
			continue
		}
		n := utf8_seq_len(p.src, p.pos)
		if n == 0 {
			out << [u8(0xef), 0xbf, 0xbd]
			p.pos++
		} else {
			for i in 0 .. n {
				out << p.src[p.pos + i]
			}
			p.pos += n
		}
	}
	return out.bytestr()
}

// utf8_seq_len returns the length of the valid UTF-8 sequence at i, or 0.
fn utf8_seq_len(s string, i int) int {
	c := s[i]
	mut n := 0
	mut lo := u8(0x80)
	mut hi := u8(0xbf)
	if c >= 0xc2 && c <= 0xdf {
		n = 2
	} else if c >= 0xe0 && c <= 0xef {
		n = 3
		if c == 0xe0 {
			lo = 0xa0
		} else if c == 0xed {
			hi = 0x9f
		}
	} else if c >= 0xf0 && c <= 0xf4 {
		n = 4
		if c == 0xf0 {
			lo = 0x90
		} else if c == 0xf4 {
			hi = 0x8f
		}
	} else {
		return 0
	}
	if i + n > s.len {
		return 0
	}
	if s[i + 1] < lo || s[i + 1] > hi {
		return 0
	}
	for k in 2 .. n {
		if s[i + k] < 0x80 || s[i + k] > 0xbf {
			return 0
		}
	}
	return n
}

// parse parses exactly one JSON value (surrounded by optional space).
pub fn parse(data []u8) !JVal {
	mut p := Parser{
		src: data.bytestr()
	}
	v := p.value()!
	p.skip_ws()
	if p.pos < p.src.len {
		return p.char_at_err('after top-level value')
	}
	return v
}

// valid is json.Valid.
pub fn valid(data []u8) bool {
	parse(data) or { return false }
	return true
}

// ---- encoding primitives ----

const hex_digits = '0123456789abcdef'

// write_str appends s as a JSON string with Go's escaping rules.
pub fn write_str(mut b strings.Builder, s string, html bool) {
	b.write_u8(`"`)
	mut i := 0
	for i < s.len {
		// copy a run of plain ASCII in one write
		run := i
		for i < s.len {
			ch := s[i]
			if ch < 0x20 || ch >= 0x80 || ch == `"` || ch == `\\` || (html && (ch == `<` || ch == `>` || ch == `&`)) {
				break
			}
			i++
		}
		if i > run {
			unsafe { b.write_ptr(s.str + run, i - run) }
			if i >= s.len {
				break
			}
		}
		c := s[i]
		if c < 0x80 {
			match c {
				`\\`, `"` {
					b.write_u8(`\\`)
					b.write_u8(c)
				}
				`\b` {
					b.write_string('\\b')
				}
				`\f` {
					b.write_string('\\f')
				}
				`\n` {
					b.write_string('\\n')
				}
				`\r` {
					b.write_string('\\r')
				}
				`\t` {
					b.write_string('\\t')
				}
				else {
					b.write_string('\\u00')
					b.write_u8(hex_digits[c >> 4])
					b.write_u8(hex_digits[c & 0xf])
				}
			}
			i++
			continue
		}
		n := utf8_seq_len(s, i)
		if n == 0 {
			b.write_string('\\ufffd')
			i++
			continue
		}
		// U+2028 / U+2029 are escaped for JSONP safety
		if n == 3 && c == 0xe2 && s[i + 1] == 0x80 && (s[i + 2] == 0xa8 || s[i + 2] == 0xa9) {
			b.write_string('\\u202')
			b.write_u8(hex_digits[s[i + 2] & 0xf])
			i += 3
			continue
		}
		for k in 0 .. n {
			b.write_u8(s[i + k])
		}
		i += n
	}
	b.write_u8(`"`)
}

pub fn write_bytes(mut b strings.Builder, data []u8) {
	b.write_u8(`"`)
	b.write_string(base64.encode(data))
	b.write_u8(`"`)
}

// float_digits splits V's shortest representation of f into its decimal
// digits and the exponent e such that f = 0.d1d2... * 10^e.
fn float_digits(s0 string) (string, int) {
	mut s := s0
	mut exp := 0
	idx := s.index_any('eE')
	if idx >= 0 {
		exp = s[idx + 1..].int()
		s = s[..idx]
	}
	mut digits := ''
	mut point := s.index('.') or { s.len }
	digits = s.replace('.', '')
	// strip leading zeros
	mut lead := 0
	for lead < digits.len - 1 && digits[lead] == `0` {
		lead++
	}
	digits = digits[lead..]
	point -= lead
	digits = digits.trim_right('0')
	if digits == '' {
		return '0', 1
	}
	return digits, point + exp
}

// write_float appends f like Go's floatEncoder (bits 32 or 64).
pub fn write_float(mut b strings.Builder, f f64, bits int) ! {
	if f != f || f > 1.7976931348623157e+308 || f < -1.7976931348623157e+308 {
		return IError(&UnsupportedValueError{
			str_: go2v_float_name(f)
		})
	}
	if f == 0 {
		if 1.0 / f < 0 {
			b.write_string('-0')
		} else {
			b.write_u8(`0`)
		}
		return
	}
	neg := f < 0
	a := if neg { -f } else { f }
	repr := if bits == 32 { f32(a).str() } else { a.str() }
	digits, e := float_digits(repr)
	if neg {
		b.write_u8(`-`)
	}
	use_exp := if bits == 32 { f32(a) < 1e-6 || f32(a) >= 1e21 } else { a < 1e-6 || a >= 1e21 }
	if use_exp {
		b.write_u8(digits[0])
		if digits.len > 1 {
			b.write_u8(`.`)
			b.write_string(digits[1..])
		}
		x := e - 1
		b.write_u8(`e`)
		if x < 0 {
			b.write_u8(`-`)
			b.write_string((-x).str())
		} else {
			b.write_u8(`+`)
			b.write_string(x.str())
		}
		return
	}
	if e <= 0 {
		b.write_string('0.')
		b.write_string('0'.repeat(-e))
		b.write_string(digits)
	} else if e >= digits.len {
		b.write_string(digits)
		b.write_string('0'.repeat(e - digits.len))
	} else {
		b.write_string(digits[..e])
		b.write_u8(`.`)
		b.write_string(digits[e..])
	}
}

fn go2v_float_name(f f64) string {
	if f != f {
		return 'NaN'
	}
	if f > 0 {
		return '+Inf'
	}
	return '-Inf'
}

pub fn float_str(f f64, bits int) !string {
	mut b := strings.new_builder(24)
	write_float(mut b, f, bits)!
	return b.str()
}

// ---- dynamic (any) values ----

// enc_any encodes a value held in an `any`.
pub fn enc_any(mut b strings.Builder, v go2v.Any, mut st EncState) ! {
	if v is go2v.Nil {
		b.write_string('null')
		return
	}
	if v is Go2vJson {
		return v.go2v_jenc(mut b, mut st)
	}
	if v is &go2v.PMap[string, go2v.Any] {
		// map[string]any held as a reference map
		pm := v as &go2v.PMap[string, go2v.Any]
		if isnil(pm) {
			b.write_string('null')
			return
		}
		mut keys := pm.key_list()
		keys.sort()
		b.write_u8(`{`)
		for i, k in keys {
			if i > 0 {
				b.write_u8(`,`)
			}
			write_str(mut b, k, st.html)
			b.write_u8(`:`)
			enc_any(mut b, pm.get(k, go2v.Any(go2v.Nil{})), mut st)!
		}
		b.write_u8(`}`)
		return
	}
	match v {
		string {
			write_str(mut b, v, st.html)
		}
		bool {
			b.write_string(if v { 'true' } else { 'false' })
		}
		int {
			b.write_string(i64(v).str())
		}
		i64 {
			b.write_string(i64(v).str())
		}
		i32 {
			b.write_string(i64(v).str())
		}
		i16 {
			b.write_string(i64(v).str())
		}
		i8 {
			b.write_string(i64(v).str())
		}
		u64 {
			b.write_string(u64(v).str())
		}
		u32 {
			b.write_string(u64(v).str())
		}
		u16 {
			b.write_string(u64(v).str())
		}
		u8 {
			b.write_string(u64(v).str())
		}
		f64 {
			write_float(mut b, v, 64)!
		}
		f32 {
			write_float(mut b, f64(v), 32)!
		}
		[]go2v.Any {
			b.write_u8(`[`)
			for i, x in v {
				if i > 0 {
					b.write_u8(`,`)
				}
				enc_any(mut b, x, mut st)!
			}
			b.write_u8(`]`)
		}
		map[string]go2v.Any {
			mut keys := v.keys()
			keys.sort()
			b.write_u8(`{`)
			for i, k in keys {
				if i > 0 {
					b.write_u8(`,`)
				}
				write_str(mut b, k, st.html)
				b.write_u8(`:`)
				enc_any(mut b, v[k] or { go2v.Any(go2v.Nil{}) }, mut st)!
			}
			b.write_u8(`}`)
		}
		[]string {
			b.write_u8(`[`)
			for i, x in v {
				if i > 0 {
					b.write_u8(`,`)
				}
				write_str(mut b, x, st.html)
			}
			b.write_u8(`]`)
		}
		map[string]string {
			mut keys := v.keys()
			keys.sort()
			b.write_u8(`{`)
			for i, k in keys {
				if i > 0 {
					b.write_u8(`,`)
				}
				write_str(mut b, k, st.html)
				b.write_u8(`:`)
				write_str(mut b, v[k] or { '' }, st.html)
			}
			b.write_u8(`}`)
		}
		[]u8 {
			write_bytes(mut b, v)
		}
		[]int {
			b.write_u8(`[`)
			for i, x in v {
				if i > 0 {
					b.write_u8(`,`)
				}
				b.write_string(x.str())
			}
			b.write_u8(`]`)
		}
		[]f64 {
			b.write_u8(`[`)
			for i, x in v {
				if i > 0 {
					b.write_u8(`,`)
				}
				write_float(mut b, x, 64)!
			}
			b.write_u8(`]`)
		}
		[]map[string]go2v.Any {
			b.write_u8(`[`)
			for i, x in v {
				if i > 0 {
					b.write_u8(`,`)
				}
				enc_any(mut b, go2v.pany(x), mut st)!
			}
			b.write_u8(`]`)
		}
		else {
			if go_reflect.known_idx(go2v.any_tix(v)) {
				return enc_reflect(mut b, go_reflect.value_of(v), mut st)
			}
			return IError(&UnsupportedTypeError{
				type_: 'go2v: dynamic value without JSON support (' + v.type_name() + ')'
			})
		}
	}
}

// enc_reflect encodes slices, arrays, pointers and string-keyed maps of
// JSON-capable elements (e.g. []T of a struct T boxed in any) through their
// reflect descriptors.
fn enc_reflect(mut b strings.Builder, rv go_reflect.Value, mut st EncState) ! {
	k := rv.kind()
	if k == go_reflect.Kind(23) || k == go_reflect.Kind(17) {
		if k == go_reflect.Kind(23) && rv.is_nil() {
			b.write_string('null')
			return
		}
		b.write_u8(`[`)
		for i in 0 .. rv.len() {
			if i > 0 {
				b.write_u8(`,`)
			}
			enc_any(mut b, rv.index(i).interface_(), mut st)!
		}
		b.write_u8(`]`)
		return
	}
	if k == go_reflect.Kind(22) {
		if rv.is_nil() {
			b.write_string('null')
			return
		}
		return enc_any(mut b, rv.elem().interface_(), mut st)
	}
	if k == go_reflect.Kind(21) {
		if rv.is_nil() {
			b.write_string('null')
			return
		}
		mut keys := map[string]go_reflect.Value{}
		for kv in rv.map_keys() {
			ka := kv.interface_()
			if ka !is string {
				return IError(&UnsupportedTypeError{
					type_: 'go2v: map key without JSON support'
				})
			}
			keys[ka as string] = kv
		}
		mut names := keys.keys()
		names.sort()
		b.write_u8(`{`)
		for i, n in names {
			if i > 0 {
				b.write_u8(`,`)
			}
			write_str(mut b, n, st.html)
			b.write_u8(`:`)
			enc_any(mut b, rv.map_index(keys[n] or { go_reflect.Value{} }).interface_(), mut st)!
		}
		b.write_u8(`}`)
		return
	}
	return IError(&UnsupportedTypeError{
		type_: 'go2v: dynamic value without JSON support (' + rv.type_().str() + ')'
	})
}

// to_any converts a parsed value into Go's generic representation:
// map[string]any, []any, float64, string, bool and nil.
pub fn to_any(j JVal) go2v.Any {
	match j.kind {
		.null {
			return go2v.Any(go2v.Nil{})
		}
		.bool_ {
			return go2v.Any(j.b)
		}
		.number {
			return go2v.Any(j.s.f64())
		}
		.string_ {
			return go2v.Any(j.s)
		}
		.array {
			mut out := []go2v.Any{cap: j.arr.len}
			for x in j.arr {
				out << to_any(x)
			}
			return go2v.pany(out)
		}
		.object {
			if any_pmap {
				// the program keeps map[string]any as a reference map
				mut pm := go2v.new_pmap[string, go2v.Any]()
				for i, k in j.keys {
					pm.set(k, to_any(j.vals[i]))
				}
				return go2v.pany(pm) // V 0.5.3: Any == breaks on a directly boxed generic instance or map
			}
			mut out := map[string]go2v.Any{}
			for i, k in j.keys {
				out[k] = to_any(j.vals[i])
			}
			return go2v.pany(out)
		}
	}
}

// ---- decode state ----

pub struct DecState {
pub mut:
	err     ?IError
	struct_ string
	path    []string
	use_num bool
	// Decoder.DisallowUnknownFields
	disallow bool
}

pub fn (mut st DecState) unknown_field(k string) {
	if !st.disallow {
		return
	}
	if _ := st.err {
		return
	}
	st.err = error('json: unknown field "' + k + '"')
}

// to_any decodes into interface{}, honoring Decoder.UseNumber.
pub fn (st &DecState) to_any(j JVal) go2v.Any {
	if !st.use_num {
		return to_any(j)
	}
	return to_any_num(j)
}

fn to_any_num(j JVal) go2v.Any {
	match j.kind {
		.number {
			return go2v.Any(Number(j.raw()))
		}
		.array {
			mut out := []go2v.Any{cap: j.arr.len}
			for x in j.arr {
				out << to_any_num(x)
			}
			return go2v.pany(out)
		}
		.object {
			if any_pmap {
				mut pm := go2v.new_pmap[string, go2v.Any]()
				for i, k in j.keys {
					pm.set(k, to_any_num(j.vals[i]))
				}
				return go2v.pany(pm) // V 0.5.3: Any == breaks on a directly boxed generic instance or map
			}
			mut out := map[string]go2v.Any{}
			for i, k in j.keys {
				out[k] = to_any_num(j.vals[i])
			}
			return go2v.pany(out)
		}
		else {
			return to_any(j)
		}
	}
}

pub fn (mut st DecState) type_err(j JVal, type_ string) {
	if _ := st.err {
		return
	}
	st.err = IError(&UnmarshalTypeError{
		value:     value_desc(j)
		type_name: type_
		struct_: st.struct_
		field:   st.path.join('.')
	})
}

pub fn (mut st DecState) num_err(j JVal, type_ string) {
	if _ := st.err {
		return
	}
	st.err = IError(&UnmarshalTypeError{
		value:     'number ' + j.s
		type_name: type_
		struct_: st.struct_
		field:   st.path.join('.')
	})
}

pub fn (mut st DecState) set_err(e IError) {
	if _ := st.err {
		return
	}
	st.err = e
}

pub fn (st &DecState) finish() ! {
	if e := st.err {
		return e
	}
}

fn value_desc(j JVal) string {
	return match j.kind {
		.null { 'null' }
		.bool_ { 'bool' }
		.number { 'number' }
		.string_ { 'string' }
		.array { 'array' }
		.object { 'object' }
	}
}

// field_match reports whether an object key selects a Go field: exact
// name first (handled by the caller's ordering), then case-insensitively.
pub fn field_match(key string, name string) bool {
	return key == name || key.to_lower() == name.to_lower()
}

// int_of parses an integer literal; ok is false for fractions/overflow.
pub fn int_of(s string, bits int) (i64, bool) {
	if s.contains_any('.eE') {
		return 0, false
	}
	neg := s.starts_with('-')
	digits := if neg { s[1..] } else { s }
	mut v := u64(0)
	lim := if neg { u64(1) << (bits - 1) } else { (u64(1) << (bits - 1)) - 1 }
	for c in digits {
		d := u64(c - `0`)
		if v > (lim - d) / 10 {
			return 0, false
		}
		v = v * 10 + d
	}
	if neg {
		return -i64(v), true
	}
	return i64(v), true
}

pub fn uint_of(s string, bits int) (u64, bool) {
	if s.contains_any('.eE-') {
		return 0, false
	}
	mut v := u64(0)
	lim := if bits == 64 { max_u64 } else { (u64(1) << bits) - 1 }
	for c in s {
		d := u64(c - `0`)
		if v > (lim - d) / 10 {
			return 0, false
		}
		v = v * 10 + d
	}
	return v, true
}

pub fn bytes_of(s string) ?[]u8 {
	return base64.decode(s)
}

// ---- Indent / Compact ----

fn newline(mut b strings.Builder, prefix string, indent string, depth int) {
	b.write_u8(`\n`)
	b.write_string(prefix)
	for _ in 0 .. depth {
		b.write_string(indent)
	}
}

// indent_into re-indents valid compact or spaced JSON like Go's Indent.
pub fn indent_into(mut b strings.Builder, src []u8, prefix string, indent string) {
	mut depth := 0
	mut need_indent := false
	mut in_str := false
	mut esc := false
	for c in src {
		if in_str {
			b.write_u8(c)
			if esc {
				esc = false
			} else if c == `\\` {
				esc = true
			} else if c == `"` {
				in_str = false
			}
			continue
		}
		if is_space(c) {
			continue
		}
		if need_indent && c != `]` && c != `}` {
			need_indent = false
			depth++
			newline(mut b, prefix, indent, depth)
		}
		match c {
			`"` {
				in_str = true
				b.write_u8(c)
			}
			`{`, `[` {
				need_indent = true
				b.write_u8(c)
			}
			`,` {
				b.write_u8(c)
				newline(mut b, prefix, indent, depth)
			}
			`:` {
				b.write_u8(c)
				b.write_u8(` `)
			}
			`}`, `]` {
				if need_indent {
					need_indent = false
				} else {
					depth--
					newline(mut b, prefix, indent, depth)
				}
				b.write_u8(c)
			}
			else {
				b.write_u8(c)
			}
		}
	}
}

pub fn indent_bytes(src []u8, prefix string, indent string) []u8 {
	mut b := strings.new_builder(src.len * 2)
	indent_into(mut b, src, prefix, indent)
	return b
}

// indent is json.Indent: dst gets src re-indented.
pub fn indent(mut dst strings.Builder, src []u8, prefix string, ind string) ! {
	parse(src)!
	indent_into(mut dst, src, prefix, ind)
}

pub fn compact(mut dst strings.Builder, src []u8) ! {
	parse(src)!
	mut in_str := false
	mut esc := false
	for c in src {
		if in_str {
			dst.write_u8(c)
			if esc {
				esc = false
			} else if c == `\\` {
				esc = true
			} else if c == `"` {
				in_str = false
			}
			continue
		}
		if is_space(c) {
			continue
		}
		if c == `"` {
			in_str = true
		}
		dst.write_u8(c)
	}
}

// html_escape is json.HTMLEscape.
pub fn html_escape(mut dst strings.Builder, src []u8) {
	for c in src {
		if c == `<` || c == `>` || c == `&` {
			dst.write_string('\\u00')
			dst.write_u8(hex_digits[c >> 4])
			dst.write_u8(hex_digits[c & 0xf])
		} else {
			dst.write_u8(c)
		}
	}
}

// ---- RawMessage / Number ----

pub type RawMessage = []u8

pub type Number = string

pub fn (n Number) str() string {
	return string(n)
}

pub fn (n Number) float64() !f64 {
	return string(n).f64()
}

pub fn (n Number) int64() !i64 {
	return string(n).i64()
}

// ---- Encoder / Decoder ----

@[heap]
pub struct Encoder {
mut:
	w           go_io.Writer
	prefix      string
	indent_     string
	escape_html bool = true
}

pub fn new_encoder(w go_io.Writer) &Encoder {
	return &Encoder{
		w: w
	}
}

pub fn (mut e Encoder) set_indent(prefix string, ind string) {
	e.prefix = prefix
	e.indent_ = ind
}

pub fn (mut e Encoder) set_escape_html(on bool) {
	e.escape_html = on
}

pub fn (e &Encoder) html() bool {
	return e.escape_html
}

// write_value writes one encoded value followed by a newline.
pub fn (mut e Encoder) write_value(enc []u8) ! {
	mut out := enc.clone()
	if e.prefix != '' || e.indent_ != '' {
		out = indent_bytes(enc, e.prefix, e.indent_)
	}
	out << `\n`
	e.w.write(out)!
}

@[heap]
pub struct Decoder {
mut:
	r        go_io.Reader
	buf      []u8
	pos      int
	eof      bool
	use_num  bool
	disallow bool
}

// input_offset is Decoder.InputOffset (buf keeps every byte read, so pos is
// the absolute offset).
pub fn (d &Decoder) input_offset() i64 {
	return i64(d.pos)
}

pub fn new_decoder(r go_io.Reader) &Decoder {
	return &Decoder{
		r: r
	}
}

pub fn (mut d Decoder) use_number() {
	d.use_num = true
}

pub fn (d &Decoder) disallows() bool {
	return d.disallow
}

pub fn (mut d Decoder) disallow_unknown_fields() {
	d.disallow = true
}

fn (mut d Decoder) fill() bool {
	if d.eof {
		return false
	}
	mut chunk := []u8{len: 4096}
	n := d.r.read(mut chunk) or {
		d.eof = true
		return false
	}
	if n <= 0 {
		d.eof = true
		return false
	}
	d.buf << chunk[..n]
	return true
}

// more is Decoder.More: whether another array element or value follows.
pub fn (mut d Decoder) more() bool {
	for {
		for d.pos < d.buf.len && is_space(d.buf[d.pos]) {
			d.pos++
		}
		if d.pos < d.buf.len {
			c := d.buf[d.pos]
			return c != `]` && c != `}`
		}
		if !d.fill() {
			return false
		}
	}
	return false
}

// next_value reads the next complete JSON value from the stream.
pub fn (mut d Decoder) next_value() !JVal {
	for {
		mut p := Parser{
			src: d.buf[d.pos..].bytestr()
		}
		p.skip_ws()
		if p.pos >= p.src.len {
			if d.fill() {
				continue
			}
			return error('EOF')
		}
		v := p.value() or {
			if err.msg() == 'unexpected end of JSON input' && d.fill() {
				continue
			}
			if err.msg() == 'unexpected end of JSON input' {
				return error('unexpected EOF')
			}
			return err
		}
		// a number at the end of the buffer may continue in the next read
		if v.kind == .number && p.pos >= p.src.len && d.fill() {
			continue
		}
		d.pos += p.pos
		return v
	}
	return error('EOF')
}

pub fn (d &Decoder) use_numbers() bool {
	return d.use_num
}

// marshal_raw finishes a top-level Marshal of generated output.
pub fn marshal_raw(b strings.Builder) []u8 {
	return b
}

// go2v_stringer marks fmt.Stringer implementers (see go2v.Stringer).
pub fn (_ Number) go2v_stringer() {}

// go2v_any_anchor makes V generate the go2v.Any conversions of these
// types (needed when an interface holding them converts to go2v.Any).
pub fn go2v_any_anchor() []go2v.Any {
	_ := go2v.Stringer(Number(''))
	return [go2v.Any(Number(''))]
}

// Delim is json.Delim: one of [ ] { }.
pub type Delim = rune

pub fn (d Delim) str() string {
	return rune(d).str()
}

// token is Decoder.Token: delimiters come back as Delim, scalars as
// their decoded value; commas and colons are skipped.
pub fn (mut d Decoder) token() !go2v.Any {
	for {
		for d.pos < d.buf.len && (is_space(d.buf[d.pos]) || d.buf[d.pos] == `,`
			|| d.buf[d.pos] == `:`) {
			d.pos++
		}
		if d.pos < d.buf.len {
			break
		}
		if !d.fill() {
			return error('EOF')
		}
	}
	c := d.buf[d.pos]
	if c == `[` || c == `]` || c == `{` || c == `}` {
		d.pos++
		return go2v.Any(Delim(rune(c)))
	}
	v := d.next_value()!
	if d.use_num && v.kind == .number {
		return go2v.Any(Number(v.raw()))
	}
	return to_any(v)
}

// BufferedReader serves Decoder.Buffered: the bytes read ahead.
pub struct BufferedReader {
mut:
	b   []u8
	pos int
}

pub fn (mut r BufferedReader) read(mut p []u8) !int {
	if r.pos >= r.b.len {
		return go_io.eof
	}
	n := copy(mut p, r.b[r.pos..])
	r.pos += n
	return n
}

pub fn (d &Decoder) buffered() go_io.Reader {
	return &BufferedReader{
		b:     d.buf[d.pos..].clone()
	}
}

// V 0.5.3 dispatches interface methods only to types some reachable code
// casts to the interface: keep go2v's dynamic Stringer checks working.
fn go2v_keep_shim_casts() {
	_ = go2v.Stringer(Number(''))
}

const go2v_keep_shim_casts_ref = voidptr(go2v_keep_shim_casts)

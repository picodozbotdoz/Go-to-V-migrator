// Runtime support shared by all go2v-generated modules.
module go2v

import math
import time
import runtime
import strings
import os
import go_syscall
import rand
import encoding.base64 as vbase64

// GC settings and GC-collected closures (go2v_gc.h)
#flag -I @DIR
#include <go2v_gc.h>
$if amd64 && !go2v_v_closures ? {
	#flag @DIR/gcclo.o
}

fn C.GC_expand_hp(usize) int

// Goroutine scheduler (gsched.c, x86-64 Linux, gcc/clang): `go` statements
// start green goroutines on a few carrier threads, and V's semaphores,
// mutexes, sleeps and socket waits park the goroutine instead of the thread
// (go2v_gsched.h). Build with -d go2v_no_gsched for one OS thread per
// goroutine (V's spawn).
$if linux && amd64 && !tinyc && !go2v_no_gsched ? {
	#flag @DIR/gsched.o
	#include <go2v_gsched.h>
}

fn C.go2v_gspawn(voidptr, voidptr, voidptr, voidptr) int

struct GoFn {
	f fn () = unsafe { nil }
}

fn go_thunk(arg voidptr) voidptr {
	g := unsafe { &GoFn(arg) }
	g.f()
	return unsafe { nil }
}

// go_spawn runs f as a goroutine (a Go `go` statement).
pub fn go_spawn(f fn ()) {
	$if linux && amd64 && !tinyc && !go2v_no_gsched ? {
		C.go2v_gspawn(unsafe { nil }, unsafe { nil }, voidptr(go_thunk), &GoFn{f})
	} $else {
		spawn f()
	}
}

// init grows the GC heap to 12 MB at once: package inits (reflect
// descriptors, tables) allocate ~10 MB, and growing from libgc's small
// default heap runs several collections on the way. The
// GC_INITIAL_HEAP_SIZE env var, read by GC_INIT, wins when set.
fn init() {
	$if gcboehm ? {
		if C.getenv(c'GC_INITIAL_HEAP_SIZE') == unsafe { nil } {
			C.GC_expand_hp(usize(12) << 20)
		}
	}
}

// Any is Go's empty interface (`any` / `interface{}`).
pub interface Any {}

// str keeps V from generating its own str() for Any: that one enumerates
// every implementer (and, through their fields, nearly every struct of the
// program) whenever any struct holding an Any field is printed by V.
pub fn (a Any) str() string {
	return fmt_any_tab(a) or { fmt_any_fallback(a, `v`, false) }
}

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

// iface_typ is the dynamic type tag of interface value x (V 0.5.3 header:
// { _object, u32 _typ:31 | _object_is_boxed:1 }); comptime field loops
// cannot call type_idx().
pub fn iface_typ[T](x T) u32 {
	return unsafe { *(&u32(voidptr(u64(voidptr(&x)) + u64(sizeof(voidptr))))) } & 0x7fffffff
}

// ptrbox_typs holds the interface type tags of all go2v pointer boxes
// (Go2vPtrBox*), registered by their modules' consts (reg_ptrbox).
// (an open-addressing set in a plain C array: module consts run before
// __global initializers; tags are nonzero 31-bit hashes)
__global ptrbox_tab [8192]u32

pub fn reg_ptrbox(t u32) bool {
	mut i := int(t & 8191)
	for _ in 0 .. 8192 {
		if ptrbox_tab[i] == 0 || ptrbox_tab[i] == t {
			ptrbox_tab[i] = t
			return true
		}
		i = (i + 1) & 8191
	}
	return false
}

@[inline]
pub fn is_ptrbox_typ(t u32) bool {
	mut i := int(t & 8191)
	for {
		v := ptrbox_tab[i]
		if v == t {
			return true
		}
		if v == 0 {
			return false
		}
		i = (i + 1) & 8191
	}
	return false
}

const go2v_pbreg_builder = reg_ptrbox(iface_typ(Any(Go2vPtrBoxBuilder{})))

// iface_id is the Go identity of an interface value: the pointer a
// go2v pointer box (Go2vPtrBox*) wraps, else the held object pointer.
pub fn iface_id[T](x T) voidptr {
	p := ikey(x)
	if !isnil(p) && is_ptrbox_typ(iface_typ(x)) {
		return unsafe { *(&voidptr(p)) }
	}
	return p
}

// box_of reports whether interface value x holds a go2v pointer box
// (Go2vPtrBoxX) of the pointer type T = &X: a type parameter instantiated
// with a pointer sees the box, not &X, as the dynamic type. The box's first
// field is the pointer, so unbox2[I, T] reads it like a held &X.
pub fn box_of[T, I](x I) bool {
	// V 0.5.3's late body check also instantiates non-interface I
	$if I is $interface {
		tn := x.type_name()
		if !tn.contains('Go2vPtrBox') {
			return false
		}
		mut en := typeof[T]().name
		if !en.starts_with('&') || en.contains('[') {
			return false
		}
		en = en[1..]
		tm := if tn.contains('.') { tn.all_before_last('.') } else { '' }
		em := if en.contains('.') { en.all_before_last('.') } else { '' }
		return tm == em && tn.all_after_last('.').trim_string_left('Go2vPtrBox') == en.all_after_last('.')
	} $else {
		return false
	}
}

// reint reinterprets s as D (same layout): a captured generic value
// re-typed for one instance of a monomorphized generic closure.
pub fn reint[D](p voidptr) D {
	return unsafe { (&Cell[D](p)).v }
}

// mkey is the PMap key of x: field values for structs, identity otherwise.
pub fn mkey[T](x T) string {
	$if T is IError {
		// (V 0.5.3 takes IError for a $struct)
		return u64(iface_id(x)).str()
	} $else $if T is $pointer {
		// pointer keys compare by identity (V 0.5.3 takes &S for a $struct)
		return u64(voidptr(x)).str()
	} $else $if T is $struct {
		mut s := ''
		$for f in T.fields {
			fv := x.$(f.name)
			$if f.indirections > 0 {
				// pointer fields compare by identity (formatting would
				// walk, and depend on, the pointee)
				s += u64(voidptr(fv)).hex() + '\x1f'
			} $else $if f.typ is $interface {
				// interface fields: dynamic type + identity (V's '${fv}'
				// emits invalid C for interface fields here)
				// inline: V 0.5.3 miscompiles generic calls taking fv here
				w := unsafe { &u64(voidptr(&fv)) }
				tg := u32(unsafe { w[1] }) & 0x7fffffff
				mut id := unsafe { w[0] }
				if id != 0 && is_ptrbox_typ(tg) {
					id = unsafe { *(&u64(voidptr(id))) }
				}
				s += '${tg}:' + id.hex() + '\x1f'
			} $else {
				s += mkey(fv) + '\x1f' // not '${fv}': V's str() walks every nested type
			}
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
	} $else $if T.unaliased_typ is $array {
		return '${x}' // Go array keys compare by value
	} $else $if T.unaliased_typ is $array_fixed {
		return '${x}'
	} $else $if T is $interface {
		return u64(iface_id(x)).str()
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

// == stands in for V's generated struct eq, which compares the key maps
// and breaks in C for fixed-array keys (map_eq of [N]T values). Go maps
// are not comparable; an Any holding one only compares here, by key set.
pub fn (a PMap[K, V]) == (b PMap[K, V]) bool {
	return a.keys.len == b.keys.len && a.keys.keys() == b.keys.keys()
}

// clone is maps.Clone on a PMap (a nil map stays nil).
pub fn (m &PMap[K, V]) clone() &PMap[K, V] {
	if isnil(m) {
		return unsafe { m }
	}
	return &PMap[K, V]{
		keys: m.keys.clone()
		vals: m.vals.clone()
	}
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

// key_list returns the keys (empty for a nil map).
pub fn (m &PMap[K, V]) key_list() []K {
	if isnil(m) {
		return []K{}
	}
	return m.keys.values()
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
		// inline set: V 0.5.2 miscompiles the generic method call
		// m.set(k, vals[i]) when pmap_of has several instantiations in one
		// program (the key reaches set as (voidptr)&k).
		p := mkey(k)
		unsafe {
			m.keys[p] = k
			m.vals[p] = vals[i]
		}
	}
	return m
}

// Type tests on Any compare type indexes instead of using `is`/`match`:
// V registers T and &T as distinct union members of an empty interface and
// then emits duplicate C fields. Go's *T and T are told apart only by the
// static type the translator asks for.

pub fn is_type[T](x Any) bool {
	return any_tix(x) == typeof[T]().idx
}

// unbox returns the value of dynamic type T held by x.
pub fn unbox[T](x Any) T {
	if any_tix(x) != typeof[T]().idx {
		panic('interface conversion: interface {} is ${x.type_name()}, not ${typeof[T]().name}')
	}
	p := ikey(x)
	r := unsafe { &T(p) }
	return *r
}

// unref returns the pointer of dynamic type &T held by x.
pub fn unref[T](x Any) &T {
	if any_tix(x) != typeof[T]().idx {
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
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

struct PtrCell[T] {
	p &T = unsafe { nil }
}

// str avoids V's generated str(), which miscompiles when T is a pointer.
fn (c PtrCell[T]) str() string {
	return 'PtrCell'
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

// read mirrors strings.Reader.Read for the go_io.Reader shim interface.
pub fn (mut r StrReader) read(mut p []u8) !int {
	if r.i >= r.s.len {
		return error('EOF')
	}
	if p.len == 0 {
		return 0
	}
	mut n := 0
	for n < p.len && r.i < r.s.len {
		p[n] = r.s[r.i]
		r.i++
		n++
	}
	return n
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
	mut u := if neg { u64(0) - u64(i) } else { u64(i) }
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

// ---- dynamic format strings ----

// DynFormatter is implemented by structs that the translator generates for
// composite (slice/map/struct) and Stringer/error values passed through the
// run-time format path. It lets fmt_arg render any verb exactly like the
// static per-type helpers do.
pub interface DynFormatter {
	go2v_dyn_fmt(verb u8, plus bool, prec int) string
	go2v_dyn_type() string
}

// sprintf is a run-time fmt.Sprintf for format strings that are not known
// at translation time.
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
		if i < format.len && format[i] == `*` {
			i++
			if ai < args.len {
				width = star_arg(args[ai])
				ai++
			}
			if width < 0 {
				minus = true
				width = -width
			}
		}
		for i < format.len && format[i] >= `0` && format[i] <= `9` {
			width = width * 10 + int(format[i] - `0`)
			i++
		}
		mut prec := -1
		if i < format.len && format[i] == `.` {
			i++
			prec = 0
			if i < format.len && format[i] == `*` {
				i++
				if ai < args.len {
					prec = star_arg(args[ai])
					ai++
				}
				if prec < 0 {
					prec = -1
				}
			}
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
		s := fmt_arg(args[ai], verb, plus, prec, width, minus, zero)
		ai++
		b << s.bytes()
	}
	if ai < args.len {
		b << '%!(EXTRA '.bytes()
		for j in ai .. args.len {
			if j > ai {
				b << ', '.bytes()
			}
			b << (fmt_arg_type(args[j]) + '=' + fmt_arg(args[j], `v`, false, -1, 0, false, false)).bytes()
		}
		b << `)`
	}
	return b.bytestr()
}

// fmt_arg renders one Any operand like Go's fmt for the given verb. Width
// and flags are applied here so bad-verb markers can pad inside the
// %!verb(...) parentheses exactly like Go.
fn fmt_arg(a Any, verb u8, plus bool, prec int, width int, minus bool, zero bool) string {
	if any_tix(a) == typeof[Nil]().idx {
		if verb == `v` || verb == `T` {
			return fmt_pad('<nil>', width, minus, false)
		}
		return fmt_pad('%!' + verb.ascii_str() + '(<nil>)', width, minus, false)
	}
	if verb == `T` {
		return fmt_pad(fmt_arg_type(a), width, minus, false)
	}
	if a is DynFormatter {
		return fmt_pad((a as DynFormatter).go2v_dyn_fmt(verb, plus, prec), width, minus, false)
	}
	if is_error(a) {
		return fmt_err_arg(to_error(a).msg(), verb, plus, prec, width, minus, zero)
	}
	if a is Stringer && (verb == `v` || verb == `s`) {
		return fmt_string_arg((a as Stringer).str(), verb, prec, width, minus, zero)
	}
	if any_tix(a) == typeof[string]().idx {
		return fmt_string_arg(unbox2[Any, string](a), verb, prec, width, minus, zero)
	}
	if any_tix(a) == typeof[bool]().idx {
		return fmt_bool_arg(unbox2[Any, bool](a), verb, width, minus, zero)
	}
	if any_tix(a) == typeof[f64]().idx {
		return fmt_float_arg(unbox2[Any, f64](a), 'float64', verb, plus, prec, width, minus, zero)
	}
	if any_tix(a) == typeof[f32]().idx {
		return fmt_float_arg(f64(unbox2[Any, f32](a)), 'float32', verb, plus, prec, width, minus,
			zero)
	}
	if any_tix(a) == typeof[u64]().idx {
		return fmt_uint_arg(unbox2[Any, u64](a), 'uint64', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[int]().idx {
		return fmt_int_arg(i64(unbox2[Any, int](a)), 'int', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[i64]().idx {
		return fmt_int_arg(unbox2[Any, i64](a), 'int64', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[i8]().idx {
		return fmt_int_arg(i64(unbox2[Any, i8](a)), 'int8', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[i16]().idx {
		return fmt_int_arg(i64(unbox2[Any, i16](a)), 'int16', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[rune]().idx {
		return fmt_int_arg(i64(i32(unbox2[Any, rune](a))), 'int32', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[i32]().idx {
		return fmt_int_arg(i64(unbox2[Any, i32](a)), 'int32', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[u8]().idx {
		return fmt_uint_arg(u64(unbox2[Any, u8](a)), 'uint8', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[u16]().idx {
		return fmt_uint_arg(u64(unbox2[Any, u16](a)), 'uint16', verb, plus, width, minus, zero)
	}
	if any_tix(a) == typeof[u32]().idx {
		return fmt_uint_arg(u64(unbox2[Any, u32](a)), 'uint32', verb, plus, width, minus, zero)
	}
	if verb == `v` {
		// generic JSON-shaped containers: []any and map[string]any
		if any_tix(a) == typeof[[]Any]().idx {
			xs := unbox2[Any, []Any](a)
			mut parts := []string{cap: xs.len}
			for x in xs {
				parts << fmt_arg(x, verb, plus, prec, 0, false, false)
			}
			return fmt_pad('[' + parts.join(' ') + ']', width, minus, false)
		}
		if any_tix(a) == typeof[map[string]Any]().idx {
			m := unbox2[Any, map[string]Any](a)
			mut keys := m.keys()
			keys.sort()
			mut parts := []string{cap: keys.len}
			for k in keys {
				parts << k + ':' + fmt_arg(m[k] or { Any(Nil{}) }, verb, plus, prec, 0, false, false)
			}
			return fmt_pad('map[' + parts.join(' ') + ']', width, minus, false)
		}
		if a is &PMap[string, Any] {
			pm := a as &PMap[string, Any]
			mut keys := pm.key_list()
			keys.sort()
			mut parts := []string{cap: keys.len}
			for k in keys {
				parts << k + ':' + fmt_arg(pm.get(k, Any(Nil{})), verb, plus, prec, 0, false, false)
			}
			return fmt_pad('map[' + parts.join(' ') + ']', width, minus, false)
		}
		if any_tix(a) == typeof[[]string]().idx {
			return fmt_pad('[' + unbox2[Any, []string](a).join(' ') + ']', width, minus, false)
		}
	}
	return '%!' + verb.ascii_str() + '(?)'
}

// fmt_arg_type names an Any operand's dynamic Go type for %!(EXTRA ...).
fn fmt_arg_type(a Any) string {
	if any_tix(a) == typeof[Nil]().idx {
		return '<nil>'
	}
	if a is DynFormatter {
		return (a as DynFormatter).go2v_dyn_type()
	}
	if is_error(a) {
		return '?'
	}
	if any_tix(a) == typeof[string]().idx {
		return 'string'
	}
	if any_tix(a) == typeof[bool]().idx {
		return 'bool'
	}
	if any_tix(a) == typeof[f64]().idx {
		return 'float64'
	}
	if any_tix(a) == typeof[f32]().idx {
		return 'float32'
	}
	if any_tix(a) == typeof[int]().idx {
		return 'int'
	}
	if any_tix(a) == typeof[i8]().idx {
		return 'int8'
	}
	if any_tix(a) == typeof[i16]().idx {
		return 'int16'
	}
	if any_tix(a) == typeof[i64]().idx {
		return 'int64'
	}
	if any_tix(a) == typeof[rune]().idx {
		return 'int32'
	}
	if any_tix(a) == typeof[i32]().idx {
		return 'int32'
	}
	if any_tix(a) == typeof[u8]().idx {
		return 'uint8'
	}
	if any_tix(a) == typeof[u16]().idx {
		return 'uint16'
	}
	if any_tix(a) == typeof[u32]().idx {
		return 'uint32'
	}
	if any_tix(a) == typeof[u64]().idx {
		return 'uint64'
	}
	if any_tix(a) == typeof[[]Any]().idx {
		return '[]interface {}'
	}
	if any_tix(a) == typeof[map[string]Any]().idx || a is &PMap[string, Any] {
		return 'map[string]interface {}'
	}
	return '?'
}

// type_name_fallback is %T for values the generated helpers do not list.
pub fn type_name_fallback(a Any) string {
	return fmt_arg_type(a)
}

fn fmt_pad(s string, width int, minus bool, zero bool) string {
	n := s.runes().len
	if n >= width {
		return s
	}
	ch := if zero { '0' } else { ' ' }
	if minus {
		return s + ch.repeat(width - n)
	}
	return ch.repeat(width - n) + s
}

// dyn_trunc truncates to n runes (rune-safe, like Go's precision on strings).
pub fn dyn_trunc(s string, n int) string {
	r := s.runes()
	if r.len <= n {
		return s
	}
	return r[..n].string()
}

fn fmt_bad(verb u8, tname string, inner string) string {
	return '%!' + verb.ascii_str() + '(' + tname + '=' + inner + ')'
}

// fmt_itoa_base renders v in the given base (2/8/16), upper for hex digits.
fn fmt_itoa_base(v u64, base u64, upper bool) string {
	if v == 0 {
		return '0'
	}
	mut x := v
	mut rev := []u8{}
	for x > 0 {
		d := x % base
		if d < 10 {
			rev << u8(u8(`0`) + u8(d))
		} else if upper {
			rev << u8(u8(`A`) + u8(d - 10))
		} else {
			rev << u8(u8(`a`) + u8(d - 10))
		}
		x /= base
	}
	mut b := []u8{}
	for i := rev.len - 1; i >= 0; i-- {
		b << rev[i]
	}
	return b.bytestr()
}

// fmt_int_arg formats a signed integer the way Go's fmt does, including
// %!verb markers for verbs that do not apply.
fn fmt_int_arg(v i64, tname string, verb u8, plus bool, width int, minus bool, zero bool) string {
	mut s := ''
	mut padded := false
	if verb == `v` || verb == `d` {
		s = v.str()
		if plus && verb == `d` && v >= 0 {
			s = '+' + s
		}
		if zero && !minus && width > s.len {
			mut sign := ''
			if s.starts_with('-') || s.starts_with('+') {
				sign = s[..1]
				s = s[1..]
			}
			s = sign + '0'.repeat(width - s.len - sign.len) + s
			padded = true
		}
	} else if verb == `c` {
		s = rune(v).str()
	} else if verb == `q` {
		s = fmt_quote_rune(rune(v))
	} else if verb == `x` || verb == `X` || verb == `o` || verb == `b` {
		base := match verb {
			`o` { u64(8) }
			`b` { u64(2) }
			else { u64(16) }
		}

		s = fmt_itoa_base(u64(v), base, verb == `X`)
		if zero && !minus && width > s.len {
			mut neg := ''
			if v < 0 {
				neg = '-'
				s = s[1..]
			}
			s = neg + '0'.repeat(width - s.len - neg.len) + s
			padded = true
		}
	} else if verb == `U` {
		mut h := fmt_itoa_base(u64(v), 16, true)
		if h.len < 4 {
			h = '0'.repeat(4 - h.len) + h
		}
		s = 'U+' + h
	} else {
		inner := fmt_pad(fmt_int_arg(v, tname, `v`, plus, 0, false, false), width, minus, zero)
		return fmt_bad(verb, tname, inner)
	}
	if padded {
		return s
	}
	return fmt_pad(s, width, minus, zero)
}

// fmt_uint_arg is fmt_int_arg for unsigned values (no negative handling).
fn fmt_uint_arg(v u64, tname string, verb u8, plus bool, width int, minus bool, zero bool) string {
	mut s := ''
	mut padded := false
	if verb == `v` || verb == `d` {
		s = v.str()
		if plus && verb == `d` {
			s = '+' + s
		}
		if zero && !minus && width > s.len {
			mut sign := ''
			if s.starts_with('+') {
				sign = s[..1]
				s = s[1..]
			}
			s = sign + '0'.repeat(width - s.len - sign.len) + s
			padded = true
		}
	} else if verb == `c` {
		s = rune(v).str()
	} else if verb == `q` {
		s = fmt_quote_rune(rune(v))
	} else if verb == `x` || verb == `X` || verb == `o` || verb == `b` {
		base := match verb {
			`o` { u64(8) }
			`b` { u64(2) }
			else { u64(16) }
		}

		s = fmt_itoa_base(v, base, verb == `X`)
		if zero && !minus && width > s.len {
			s = '0'.repeat(width - s.len) + s
			padded = true
		}
	} else if verb == `U` {
		mut h := fmt_itoa_base(v, 16, true)
		if h.len < 4 {
			h = '0'.repeat(4 - h.len) + h
		}
		s = 'U+' + h
	} else {
		inner := fmt_pad(fmt_uint_arg(v, tname, `v`, plus, 0, false, false), width, minus, zero)
		return fmt_bad(verb, tname, inner)
	}
	if padded {
		return s
	}
	return fmt_pad(s, width, minus, zero)
}

fn fmt_string_arg(s string, verb u8, prec int, width int, minus bool, zero bool) string {
	mut r := s
	if verb == `s` || verb == `v` {
		if prec >= 0 {
			r = dyn_trunc(r, prec)
		}
	} else if verb == `q` {
		if prec >= 0 {
			r = dyn_trunc(r, prec)
		}
		return fmt_pad(fmt_quote(r), width, minus, zero)
	} else if verb == `x` || verb == `X` {
		if prec >= 0 && prec < r.len {
			r = r[..prec]
		}
		r = r.bytes().hex()
		if verb == `X` {
			r = r.to_upper()
		}
		return fmt_pad(r, width, minus, zero)
	} else {
		mut inner := s
		if prec >= 0 {
			inner = dyn_trunc(inner, prec)
		}
		return fmt_bad(verb, 'string', fmt_pad(inner, width, minus, zero))
	}
	return fmt_pad(r, width, minus, zero)
}

fn fmt_bool_arg(v bool, verb u8, width int, minus bool, zero bool) string {
	if verb == `t` || verb == `v` {
		return fmt_pad(v.str(), width, minus, false)
	}
	return fmt_bad(verb, 'bool', fmt_pad(v.str(), width, minus, zero))
}

// ---- exact decimal float rounding (Go strconv semantics) ----
// value = m * 2^e2 is expanded into a little-endian decimal digit array by
// multiplying with 2 or 5 per binary exponent step, then rounded half-even
// on the exact value — identical to the static per-type helpers' output.

fn fmtdec_from_u64(m u64) []u8 {
	mut d := []u8{}
	mut x := m
	if x == 0 {
		d << 0
		return d
	}
	for x > 0 {
		d << u8(x % 10)
		x /= 10
	}
	return d
}

fn fmtdec_mul(dec []u8, m u32) []u8 {
	mut out := dec.clone()
	mut carry := u32(0)
	for i := 0; i < out.len; i++ {
		x := u32(out[i]) * m + carry
		out[i] = u8(x % 10)
		carry = x / 10
	}
	for carry > 0 {
		out << u8(carry % 10)
		carry /= 10
	}
	return out
}

fn fmtdec_str(dec []u8) string {
	mut b := []u8{}
	for i := dec.len - 1; i >= 0; i-- {
		b << u8(dec[i] + 48)
	}
	if b.len == 0 {
		b << 48
	}
	return b.bytestr()
}

// rounds m*2^e2 to prec significant digits (half-even ties on the exact
// value), strips trailing zeros, returns digits + decimal exponent of the
// leading digit.
fn fmtdec_g_round(m u64, e2 int, prec int) ([]u8, int) {
	mut dec := fmtdec_from_u64(m)
	if e2 >= 0 {
		for _ in 0 .. e2 {
			dec = fmtdec_mul(dec, 2)
		}
	} else {
		for _ in 0 .. -e2 {
			dec = fmtdec_mul(dec, 5)
		}
	}
	k := if e2 < 0 { -e2 } else { 0 }
	mut h := dec.len - 1
	for h > 0 && dec[h] == 0 {
		h -= 1
	}
	mut xpos := int(h) + 1 - k
	n := if prec < 1 { 1 } else { prec }
	d := int(h) - n
	if d < 0 {
		return dec, xpos
	}
	mut up := false
	if dec[d] > 5 {
		up = true
	} else if dec[d] == 5 {
		mut rest := false
		for i := 0; i < d; i++ {
			if dec[i] != 0 {
				rest = true
				break
			}
		}
		if rest {
			up = true
		} else {
			last := if d + 1 <= h { dec[d + 1] } else { 0 }
			up = last % 2 == 1
		}
	}
	mut i := d + 1
	if i > h {
		i = h
	}
	mut carry := 0
	if up {
		carry = 1
		for j := i; j <= h; j++ {
			x := int(dec[j]) + carry
			if x == 10 {
				dec[j] = 0
				carry = 1
			} else {
				dec[j] = u8(x)
				carry = 0
			}
		}
		if carry > 0 {
			dec << 1
			h += 1
			xpos += 1
		}
	}
	mut kept := []u8{}
	for j := i; j <= h; j++ {
		kept << dec[j]
	}
	mut lo := 0
	for lo < kept.len - 1 && kept[lo] == 0 {
		lo += 1
	}
	kept = kept[lo..]
	return kept, xpos
}

// rounds m*2^e2 at exactly prec decimals (half-even), returns digits and
// the decimal point offset k (value = digits * 10^-k).
fn fmtdec_f_round(m u64, e2 int, prec int) ([]u8, int) {
	mut dec := fmtdec_from_u64(m)
	if e2 >= 0 {
		for _ in 0 .. e2 {
			dec = fmtdec_mul(dec, 2)
		}
	} else {
		for _ in 0 .. -e2 {
			dec = fmtdec_mul(dec, 5)
		}
	}
	mut k := if e2 < 0 { -e2 } else { 0 }
	r := k - prec - 1
	if r + 1 >= dec.len {
		for dec.len <= r + 1 {
			dec << 0
		}
	}
	if r >= 0 {
		mut up := false
		if dec[r] > 5 {
			up = true
		} else if dec[r] == 5 {
			mut rest := false
			for i := 0; i < r; i++ {
				if dec[i] != 0 {
					rest = true
					break
				}
			}
			if rest {
				up = true
			} else {
				last := if r + 1 < dec.len { dec[r + 1] } else { 0 }
				up = last % 2 == 1
			}
		}
		if up {
			mut i := r + 1
			mut carry := 1
			for i < dec.len && carry > 0 {
				x := int(dec[i]) + carry
				if x == 10 {
					dec[i] = 0
					carry = 1
				} else {
					dec[i] = u8(x)
					carry = 0
				}
				i += 1
			}
			if carry > 0 {
				dec << 1
			}
		}
	}
	return dec, k
}

fn fmtdec_f_render(dec []u8, k int, prec int) string {
	mut s := ''
	if dec.len > k {
		s = fmtdec_str(dec[k..])
	} else {
		s = '0'
	}
	if prec > 0 {
		mut frac := []u8{}
		for i := 0; i < prec; i++ {
			idx := k - 1 - i
			if idx >= 0 && idx < dec.len {
				frac << u8(int(dec[idx]) + 48)
			} else {
				frac << 48
			}
		}
		s += '.' + frac.bytestr()
	}
	return s
}

fn fmtdec_g_render(kept []u8, xpos int, prec int, upper bool) string {
	n := if prec < 1 { 1 } else { prec }
	mut s := ''
	if xpos - 1 < -4 || xpos - 1 >= n {
		s = u8(kept[kept.len - 1] + 48).ascii_str()
		if kept.len > 1 {
			s += '.' + fmtdec_str(kept[..kept.len - 1])
		}
		e := xpos - 1
		se := if e < 0 { '-' } else { '+' }
		ae := if e < 0 { -e } else { e }
		mut es := ae.str()
		if ae < 10 {
			es = '0' + es
		}
		s += if upper { 'E' } else { 'e' }
		s += se + es
	} else if xpos <= 0 {
		s = '0.' + '0'.repeat(-xpos) + fmtdec_str(kept)
	} else {
		// kept is little-endian; the integer part is the last xpos digits
		ni := kept.len - xpos
		if ni <= 0 {
			s = fmtdec_str(kept) + '0'.repeat(-ni)
		} else if ni >= kept.len {
			s = fmtdec_str(kept) + '0'.repeat(ni - kept.len)
		} else {
			s = fmtdec_str(kept[ni..]) + '.' + fmtdec_str(kept[..ni])
		}
	}
	return s
}

fn fmtdec_e_render(kept []u8, xpos int, prec int, upper bool) string {
	mut s := u8(kept[kept.len - 1] + 48).ascii_str()
	if prec > 0 {
		mut frac := []u8{}
		for i := 0; i < prec; i++ {
			idx := kept.len - 2 - i
			if idx >= 0 {
				frac << u8(int(kept[idx]) + 48)
			} else {
				frac << 48
			}
		}
		s += '.' + frac.bytestr()
	}
	e := xpos - 1
	se := if e < 0 { '-' } else { '+' }
	ae := if e < 0 { -e } else { e }
	mut es := ae.str()
	if ae < 10 {
		es = '0' + es
	}
	s += if upper { 'E' } else { 'e' }
	s += se + es
	return s
}

fn fmtdec_bits64(f f64) u64 {
	return unsafe { *(&u64(voidptr(&f))) }
}

fn fmtdec_bits32(f f32) u32 {
	return unsafe { *(&u32(voidptr(&f))) }
}

// fmt_g_prec64 is Go's %.Ng for float64 (significant digits, half-even on
// the exact value, trailing zeros stripped, %e/%f style switch).
pub fn fmt_g_prec64(f f64, prec int) string {
	bits := fmtdec_bits64(f)
	mut neg := ''
	if int(bits >> 63) == 1 {
		neg = '-'
	}
	exp := int((bits >> 52) & 0x7FF)
	mant := bits & u64(0xFFFFFFFFFFFFF)
	if exp == 0x7FF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		return neg + '0'
	}
	mut m := mant
	mut e2 := 0
	if exp == 0 {
		e2 = -1074
	} else {
		m = mant | u64(0x10000000000000)
		e2 = int(exp) - 1023 - 52
	}
	kept, xpos := fmtdec_g_round(m, e2, prec)
	return neg + fmtdec_g_render(kept, xpos, prec, false)
}

pub fn fmt_g_prec32(f f32, prec int) string {
	bits := u64(fmtdec_bits32(f))
	mut neg := ''
	if bits >> 31 == 1 {
		neg = '-'
	}
	exp := int((bits >> 23) & 0xFF)
	mant := bits & u64(0x7FFFFF)
	if exp == 0xFF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		return neg + '0'
	}
	mut m := mant
	mut e2 := 0
	if exp == 0 {
		e2 = -149
	} else {
		m = mant | u64(0x800000)
		e2 = int(exp) - 127 - 23
	}
	kept, xpos := fmtdec_g_round(m, e2, prec)
	return neg + fmtdec_g_render(kept, xpos, prec, false)
}

// fmt_f_prec64 is Go's %f for float64 (fixed decimals, half-even).
pub fn fmt_f_prec64(f f64, prec int) string {
	bits := fmtdec_bits64(f)
	mut neg := ''
	if int(bits >> 63) == 1 {
		neg = '-'
	}
	exp := int((bits >> 52) & 0x7FF)
	mant := bits & u64(0xFFFFFFFFFFFFF)
	if exp == 0x7FF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		return neg + '0.' + '0'.repeat(prec)
	}
	mut m := mant
	mut e2 := 0
	if exp == 0 {
		e2 = -1074
	} else {
		m = mant | u64(0x10000000000000)
		e2 = int(exp) - 1023 - 52
	}
	dec, k := fmtdec_f_round(m, e2, prec)
	s := fmtdec_f_render(dec, k, prec)
	return neg + s
}

pub fn fmt_f_prec32(f f32, prec int) string {
	return fmt_f_prec64(f64(f), prec)
}

// fmt_e_prec64 is Go's %e for float64 (prec fraction digits, half-even).
pub fn fmt_e_prec64(f f64, prec int, upper bool) string {
	bits := fmtdec_bits64(f)
	mut neg := ''
	if int(bits >> 63) == 1 {
		neg = '-'
	}
	exp := int((bits >> 52) & 0x7FF)
	mant := bits & u64(0xFFFFFFFFFFFFF)
	if exp == 0x7FF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		mut z := neg + '0'
		if prec > 0 {
			z += '.' + '0'.repeat(prec)
		}
		ec := if upper { 'E' } else { 'e' }
		return z + ec + '+00'
	}
	mut m := mant
	mut e2 := 0
	if exp == 0 {
		e2 = -1074
	} else {
		m = mant | u64(0x10000000000000)
		e2 = int(exp) - 1023 - 52
	}
	kept, xpos := fmtdec_g_round(m, e2, prec + 1)
	return neg + fmtdec_e_render(kept, xpos, prec, upper)
}

pub fn fmt_e_prec32(f f32, prec int, upper bool) string {
	bits := u64(fmtdec_bits32(f))
	mut neg := ''
	if bits >> 31 == 1 {
		neg = '-'
	}
	exp := int((bits >> 23) & 0xFF)
	mant := bits & u64(0x7FFFFF)
	if exp == 0xFF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		mut z := neg + '0'
		if prec > 0 {
			z += '.' + '0'.repeat(prec)
		}
		ec := if upper { 'E' } else { 'e' }
		return z + ec + '+00'
	}
	mut m := mant
	mut e2 := 0
	if exp == 0 {
		e2 = -149
	} else {
		m = mant | u64(0x800000)
		e2 = int(exp) - 127 - 23
	}
	kept, xpos := fmtdec_g_round(m, e2, prec + 1)
	return neg + fmtdec_e_render(kept, xpos, prec, upper)
}

// ---- hexadecimal floats (%x/%X) and %b, ported from Go strconv fmtX ----
// mantissa aligned with its leading 1 at bit 60; prec < 0 prints the exact
// fraction until it runs out (shortest for binary floats), 0 <= prec < 15
// rounds half-even at prec nibbles (extra|(mant&1) > 1<<59), prec >= 15
// pads zeros; carry past the kept nibbles renormalizes the exponent.

fn fmt_hexfloat_impl(mant0 u64, exp0 int, mantbits int, prec int, upper bool) string {
	mut mant := mant0
	mut exp := exp0
	if mant == 0 {
		exp = 0
	}
	mant <<= 60 - mantbits
	for mant != 0 && mant & (u64(1) << 60) == 0 {
		mant <<= 1
		exp -= 1
	}
	if prec >= 0 && prec < 15 {
		shift := u64(prec * 4)
		extra := (mant << shift) & (u64(1) << 60 - 1)
		mant >>= 60 - shift
		if (extra | (mant & 1)) > (u64(1) << 59) {
			mant += 1
		}
		mant <<= 60 - shift
		if mant & (u64(1) << 61) != 0 {
			// wrapped around
			mant >>= 1
			exp += 1
		}
	}
	hc := if upper { "X" } else { "x" }
	mut s := "0" + hc + u8((mant >> 60) & 1).str()
	mant <<= 4
	if prec < 0 && mant != 0 {
		s += "."
		for mant != 0 {
			n := int((mant >> 60) & 15)
			if n < 10 {
				s += u8(48 + n).ascii_str()
			} else if upper {
				s += u8(55 + n).ascii_str()
			} else {
				s += u8(87 + n).ascii_str()
			}
			mant <<= 4
		}
	} else if prec > 0 {
		s += "."
		for _ in 0 .. prec {
			n := int((mant >> 60) & 15)
			if n < 10 {
				s += u8(48 + n).ascii_str()
			} else if upper {
				s += u8(55 + n).ascii_str()
			} else {
				s += u8(87 + n).ascii_str()
			}
			mant <<= 4
		}
	}
	pe := if upper { "P" } else { "p" }
	se := if exp < 0 { "-" } else { "+" }
	ae := if exp < 0 { -exp } else { exp }
	if ae < 100 {
		s += pe + se + u8(48 + ae / 10).ascii_str() + u8(48 + ae % 10).ascii_str()
	} else if ae < 1000 {
		s += pe + se + u8(48 + ae / 100).ascii_str() + u8(48 + ae / 10 % 10).ascii_str() + u8(48 + ae % 10).ascii_str()
	} else {
		s += pe + se + u8(48 + ae / 1000).ascii_str() + u8(48 + ae / 100 % 10).ascii_str() + u8(48 + ae / 10 % 10).ascii_str() + u8(48 + ae % 10).ascii_str()
	}
	return s
}

// fmt_hexfloat64 is Go's %x/%X on float64; prec < 0 is the shortest exact
// form, 0 <= prec fixes the fraction digit count with half-even rounding.
pub fn fmt_hexfloat64(f f64, prec int, upper bool) string {
	bits := fmtdec_bits64(f)
	mut neg := ''
	if int(bits >> 63) == 1 {
		neg = '-'
	}
	exp := int((bits >> 52) & 0x7FF)
	mut mant := bits & u64(0xFFFFFFFFFFFFF)
	if exp == 0x7FF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	mut e := exp
	if exp == 0 {
		e = 1
	} else {
		mant |= u64(0x10000000000000)
	}
	e += -1023
	return neg + fmt_hexfloat_impl(mant, e, 52, prec, upper)
}

pub fn fmt_hexfloat32(f f32, prec int, upper bool) string {
	bits := u64(fmtdec_bits32(f))
	mut neg := ''
	if bits >> 31 == 1 {
		neg = '-'
	}
	exp := int((bits >> 23) & 0xFF)
	mut mant := bits & u64(0x7FFFFF)
	if exp == 0xFF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	mut e := exp
	if exp == 0 {
		e = 1
	} else {
		mant |= u64(0x800000)
	}
	e += -127
	return neg + fmt_hexfloat_impl(mant, e, 23, prec, upper)
}

// fmt_bfloat64 is Go's %b on float64: decimal mantissa times 2^exp, the
// exponent always signed; zeros and subnormals use the denormal exponent.
pub fn fmt_bfloat64(f f64) string {
	bits := fmtdec_bits64(f)
	mut neg := ''
	if int(bits >> 63) == 1 {
		neg = '-'
	}
	exp := int((bits >> 52) & 0x7FF)
	mant := bits & u64(0xFFFFFFFFFFFFF)
	if exp == 0x7FF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		return neg + '0p-1074'
	}
	if exp == 0 {
		return neg + mant.str() + 'p-1074'
	}
	x := int(exp) - 1023 - 52
	xs := if x < 0 { '-' } else { '+' }
	return neg + (mant | u64(0x10000000000000)).str() + 'p' + xs + (if x < 0 { -x } else { x }).str()
}

pub fn fmt_bfloat32(f f32) string {
	bits := u64(fmtdec_bits32(f))
	mut neg := ''
	if bits >> 31 == 1 {
		neg = '-'
	}
	exp := int((bits >> 23) & 0xFF)
	mant := bits & u64(0x7FFFFF)
	if exp == 0xFF {
		if mant == 0 {
			return neg + 'Inf'
		}
		return 'NaN'
	}
	if mant == 0 && exp == 0 {
		return neg + '0p-149'
	}
	if exp == 0 {
		return neg + mant.str() + 'p-149'
	}
	x := int(exp) - 127 - 23
	xs := if x < 0 { '-' } else { '+' }
	return neg + (mant | u64(0x800000)).str() + 'p' + xs + (if x < 0 { -x } else { x }).str()
}

fn fmt_float_arg(f f64, tname string, verb u8, plus bool, prec int, width int, minus bool, zero bool) string {
	mut s := ''
	if verb == `v` || verb == `g` || verb == `G` {
		if prec >= 0 {
			if tname == 'float32' {
				s = fmt_g_prec32(f32(f), prec)
			} else {
				s = fmt_g_prec64(f, prec)
			}
			if verb == `G` {
				s = s.replace('e', 'E')
			}
		} else if tname == 'float32' {
			s = sfmt_g(f32(f).str())
		} else {
			s = sfmt_f64(f)
		}
	} else if verb == `f` || verb == `F` {
		mut p := prec
		if p < 0 {
			p = 6
		}
		s = fmt_f_prec64(f, p)
	} else if verb == `e` || verb == `E` {
		mut p := prec
		if p < 0 {
			p = 6
		}
		s = fmt_e_prec64(f, p, verb == `E`)
	} else if verb == `x` || verb == `X` {
		if tname == 'float32' {
			s = fmt_hexfloat32(f32(f), prec, verb == `X`)
		} else {
			s = fmt_hexfloat64(f, prec, verb == `X`)
		}
	} else if verb == `b` {
		if tname == 'float32' {
			s = fmt_bfloat32(f32(f))
		} else {
			s = fmt_bfloat64(f)
		}
	} else {
		inner :=
			fmt_pad(fmt_float_arg(f, tname, `v`, plus, -1, 0, false, false), width, minus, zero)
		return fmt_bad(verb, tname, inner)
	}
	return fmt_pad(s, width, minus, zero)
}

fn fmt_err_arg(msg string, verb u8, plus bool, prec int, width int, minus bool, zero bool) string {
	_ = plus
	mut r := msg
	if verb == `s` || verb == `v` || verb == `q` || verb == `x` || verb == `X` {
		if prec >= 0 {
			r = dyn_trunc(r, prec)
		}
		if verb == `q` {
			return fmt_pad(fmt_quote(r), width, minus, false)
		}
		if verb == `x` || verb == `X` {
			r = r.bytes().hex()
			if verb == `X` {
				r = r.to_upper()
			}
		}
		return fmt_pad(r, width, minus, false)
	}
	return fmt_bad(verb, 'error', fmt_pad(msg, width, minus, zero))
}

// fmt_quote renders a Go quoted string literal.
fn fmt_quote(s string) string {
	mut b := []u8{}
	b << u8(34)
	for r in s.runes() {
		match r {
			`"` {
				b << '\\"'.bytes()
			}
			`\\` {
				b << '\\\\'.bytes()
			}
			`\n` {
				b << '\\n'.bytes()
			}
			`\t` {
				b << '\\t'.bytes()
			}
			`\r` {
				b << '\\r'.bytes()
			}
			`\a` {
				b << '\\a'.bytes()
			}
			`\b` {
				b << '\\b'.bytes()
			}
			`\v` {
				b << '\\v'.bytes()
			}
			`\f` {
				b << '\\f'.bytes()
			}
			else {
				if r < 32 || r == 127 {
					b << '\\x'.bytes()
					b << '${u8(r):02x}'.bytes()
				} else {
					b << r.str().bytes()
				}
			}
		}
	}
	b << u8(34)
	return b.bytestr()
}

// fmt_quote_rune renders a Go quoted rune literal.
fn fmt_quote_rune(r rune) string {
	if r == `'` {
		return "'" + '\\' + "''"
	}
	q := fmt_quote(r.str())
	return "'" + q[1..q.len - 1] + "'"
}

// sfmt_f64 formats like Go's %v for float64 (shortest repr, %g rules),
// mirroring the static helper generated by the translator.
fn sfmt_f64(f f64) string {
	if f != f {
		return 'NaN'
	}
	if f > 1.7976931348623157e+308 {
		return '+Inf'
	}
	if f < -1.7976931348623157e+308 {
		return '-Inf'
	}
	return sfmt_g(f.str())
}

fn sfmt_f32(f f64) string {
	return sfmt_g(f.str())
}

fn sfmt_g(s0 string) string {
	mut s := s0
	mut neg := false
	if s.starts_with('-') {
		neg = true
		s = s[1..]
	}
	mut mant := s
	mut exp := 0
	idx := s.index_any('eE')
	if idx >= 0 {
		mant = s[..idx]
		exp = s[idx + 1..].int()
	}
	mut intpart := mant
	mut frac := ''
	if dot := mant.index('.') {
		intpart = mant[..dot]
		frac = mant[dot + 1..]
	}
	mut digits := (intpart + frac).trim_left('0')
	lead := (intpart + frac).len - digits.len
	mut dp := intpart.len + exp - lead
	digits = digits.trim_right('0')
	if digits == '' {
		return if neg { '-0' } else { '0' }
	}
	x := dp - 1
	mut out := ''
	if x < -4 || x >= 6 {
		out = digits[..1]
		if digits.len > 1 {
			out += '.' + digits[1..]
		}
		out += 'e'
		out += if x < 0 { '-' } else { '+' }
		ax := if x < 0 { -x } else { x }
		if ax < 10 {
			out += '0'
		}
		out += ax.str()
	} else if dp <= 0 {
		out = '0.' + '0'.repeat(-dp) + digits
	} else if dp >= digits.len {
		out = digits + '0'.repeat(dp - digits.len)
	} else {
		out = digits[..dp] + '.' + digits[dp..]
	}
	return if neg { '-' + out } else { out }
}

// strconv_e renders f in Go's %e shape: d.ddd...e±dd with prec fraction
// digits (6 by default).

// strconv_f renders f with exactly prec decimals (Go's %f/%e shape needs
// fixed-width fraction digits, which V's f.str() does not provide).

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

// search_sorted mirrors sort.SearchStrings/SearchInts/SearchFloat64s.
pub fn search_sorted[T](a []T, x T) int {
	mut i, mut j := 0, a.len
	for i < j {
		h := int(u32(i + j) >> 1)
		if a[h] < x {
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
// new_buffer is bytes.NewBuffer: the buffer starts with b's contents and
// keeps b's capacity.
pub fn new_buffer(b []u8) &strings.Builder {
	mut sb := strings.new_builder(if b.cap > 0 { b.cap } else { 0 })
	sb.write(b) or {}
	return new_val[strings.Builder](sb)
}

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

// cpi is cp for interface values: V 0.5.2 checks every struct instance of
// a generic fn against an interface instance's T (`X doesn't implement
// context.Context` at 1:1), so interfaces get their own fn.
@[inline]
pub fn cpi[T](x T) T {
	return x
}

// unbox_str is unbox2 for named string types (V mis-casts &Alias(voidptr)).
pub fn unbox_str[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

// same is Go == on a comparable type parameter: identity for pointers and
// interfaces (V would compare pointees), value equality otherwise.
fn same_iface[T](a T, b T) bool {
	return a.type_idx() == b.type_idx() && iface_id[T](a) == iface_id[T](b)
}

pub fn same[T](pa voidptr, pb voidptr) bool {
	// through Cell: V's &T(p) is a value cast when T aliases a string
	$if T is $interface {
		// no locals: an argument typed by V from the first interface
		// instance got cast to the current one (WordPart -> ArithmExpr)
		return same_iface[T](unsafe { (&Cell[T](pa)).v }, unsafe { (&Cell[T](pb)).v })
	} $else $if T is $pointer {
		return unsafe { *(&voidptr(pa)) == *(&voidptr(pb)) }
	} $else {
		a := unsafe { (&Cell[T](pa)).v }
		b := unsafe { (&Cell[T](pb)).v }
		return a == b
	}
}

// GoReplacer is Go's strings.Replacer: pairs is the flat old/new sequence
// NewReplacer was called with. replace applies the pairs sequentially, which
// matches Go's single pass as long as an earlier replacement does not
// contain a later pattern (true for go2v's own uses).
@[heap]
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

// reslice is Go's s[lo:hi], where hi may exceed len(s) up to cap(s).
pub fn reslice[T](a []T, lo int, hi int) []T {
	if hi <= a.len {
		return a[lo..hi]
	}
	if hi > a.cap {
		panic('slice bounds out of range [:' + hi.str() + '] with capacity ' + a.cap.str())
	}
	mut arr := unsafe { *(&array(&a)) }
	arr.len = hi
	b := unsafe { *(&[]T(&arr)) }
	return b[lo..hi]
}

// view is Go's a[lo:hi] on a slice: it shares a's storage and keeps Go's
// capacity (cap(a)-lo), so an append that fits writes in place and hi may
// run past len up to cap. (V's own a[lo..hi] has cap == len and copies on
// append.)
@[inline]
pub fn view[T](a []T, lo int, hi int) []T {
	if lo < 0 || hi < lo || hi > a.cap {
		panic('runtime error: slice bounds out of range [' + lo.str() + ':' + hi.str() + '] with capacity ' + a.cap.str())
	}
	s := if lo <= a.len { unsafe { a[lo..lo] } } else { unsafe { a[a.len..a.len] } }
	mut arr := unsafe { *(&array(&s)) }
	if lo > a.len {
		arr.data = unsafe { &u8(a.data) + u64(lo) * u64(a.element_size) }
		arr.offset = a.offset + lo * a.element_size
	}
	arr.len = hi - lo
	arr.cap = a.cap - lo
	unsafe { arr.flags.clear(.is_slice) }
	return unsafe { *(&[]T(&arr)) }
}

// view_from is Go's a[lo:].
@[inline]
pub fn view_from[T](a []T, lo int) []T {
	if lo < 0 || lo > a.len {
		panic('runtime error: slice bounds out of range [' + lo.str() + ':' + a.len.str() + ']')
	}
	return view(a, lo, a.len)
}

// empty returns a non-nil empty slice (Go's make([]T, 0) or []T{}): V's
// empty arrays have no backing store, which go2v reads as a nil slice.
// json_nil / json_non_nil: encoding/json sets a slice to nil for `null`
// and to a non-nil (possibly empty) slice for `[...]`, in place (the target
// may be a mut parameter, which V miscompiles on reassignment).
pub fn json_nil[T](mut a []T) {
	a.clear()
	unsafe {
		mut arr := &array(&a)
		arr.data = nil
		arr.cap = 0
	}
}

pub fn json_non_nil[T](mut a []T) {
	if isnil(a.data) {
		unsafe {
			mut arr := &array(&a)
			arr.data = malloc(1)
		}
	}
}

pub fn empty[T]() []T {
	mut a := []T{}
	unsafe {
		mut arr := &array(&a)
		arr.data = malloc(1)
	}
	return a
}

// format_int mirrors strconv.FormatInt (V's format_int mishandles min i64).
pub fn format_int(i i64, base int) string {
	return format_int_base(i, base)
}

fn go2v_num_err(f string, s string, msg string) IError {
	return error('strconv.' + f + ': parsing ' + go2v_quote_str(s) + ': ' + msg)
}

fn go2v_quote_str(s string) string {
	return '"' + s.replace('\\', '\\\\').replace('"', '\\"') + '"'
}

fn go2v_parse_u(f string, s0 string, base_ int, bits int) !u64 {
	mut s := s0
	mut base := base_
	if s.len == 0 {
		return go2v_num_err(f, s0, 'invalid syntax')
	}
	base0 := base == 0
	if base == 0 {
		base = 10
		if s[0] == `0` {
			if s.len >= 3 && (s[1] | 0x20) == `b` {
				base = 2
				s = s[2..]
			} else if s.len >= 3 && (s[1] | 0x20) == `o` {
				base = 8
				s = s[2..]
			} else if s.len >= 3 && (s[1] | 0x20) == `x` {
				base = 16
				s = s[2..]
			} else {
				base = 8
				s = s[1..]
			}
		}
	}
	if base < 2 || base > 36 {
		return error('strconv.' + f + ': parsing ' + go2v_quote_str(s0) + ': invalid base ' + base.str())
	}
	bsz := if bits == 0 { 64 } else { bits }
	max_val := if bsz >= 64 { u64(0xffffffffffffffff) } else { (u64(1) << u64(bsz)) - 1 }
	mut n := u64(0)
	mut overflow := false
	for c in s {
		if c == `_` && base0 {
			continue
		}
		d := if c >= `0` && c <= `9` {
			int(c - `0`)
		} else if (c | 0x20) >= `a` && (c | 0x20) <= `z` {
			int((c | 0x20) - `a`) + 10
		} else {
			99
		}
		if d >= base {
			return go2v_num_err(f, s0, 'invalid syntax')
		}
		if overflow {
			continue
		}
		if n > (max_val - u64(d)) / u64(base) {
			overflow = true
			continue
		}
		n = n * u64(base) + u64(d)
	}
	if overflow {
		return go2v_num_err(f, s0, 'value out of range')
	}
	return n
}

// parse_uint mirrors strconv.ParseUint, including range errors.
pub fn parse_uint(s string, base int, bits int) !u64 {
	return go2v_parse_u('ParseUint', s, base, bits)
}

// parse_int mirrors strconv.ParseInt, including range errors.
pub fn parse_int(s0 string, base int, bits int) !i64 {
	if s0.len == 0 {
		return go2v_num_err('ParseInt', s0, 'invalid syntax')
	}
	mut s := s0
	neg := s[0] == `-`
	if s[0] == `+` || s[0] == `-` {
		s = s[1..]
	}
	un := go2v_parse_u('ParseInt', s, base, 64) or {
		return error(err.msg().replace(go2v_quote_str(s), go2v_quote_str(s0)))
	}
	bsz := u64(if bits == 0 { 64 } else { bits })
	cutoff := u64(1) << (bsz - 1)
	if !neg && un >= cutoff {
		return go2v_num_err('ParseInt', s0, 'value out of range')
	}
	if neg && un > cutoff {
		return go2v_num_err('ParseInt', s0, 'value out of range')
	}
	return if neg { i64(u64(0) - un) } else { i64(un) }
}

// sel_wait backs off between polling rounds of a select that has no ready
// arm: it yields briefly at first, then sleeps up to 1ms, and returns the
// next round number.
pub fn sel_wait(n int) int {
	if n < 50 {
		time.sleep(20 * time.microsecond)
	} else if n < 500 {
		time.sleep(200 * time.microsecond)
	} else {
		time.sleep(time.millisecond)
	}
	return n + 1
}

// Empty is Go's struct{}: one shared type so chan struct{} and
// map[K]struct{} values cross module boundaries.
pub struct Empty {}

pub fn (e Empty) str() string {
	return '{}'
}

// fmt_any_fallback formats an Any whose dynamic type the static helper
// does not enumerate (generic []any / map[string]any values).
pub fn fmt_any_fallback(a Any, verb u8, plus bool) string {
	s := fmt_arg(a, `v`, plus, -1, 0, false, false)
	if s == '%!v(?)' {
		return '?'
	}
	return s
}

// ---- strings / os / strconv helpers for mapped std calls ----

pub fn str_map(f fn (rune) rune, s string) string {
	mut out := []rune{}
	for r in s.runes() {
		m := f(r)
		if m >= 0 && i32(m) >= 0 {
			out << m
		}
	}
	return out.string()
}

pub fn str_trim_left_func(s string, f fn (rune) bool) string {
	rs := s.runes()
	mut i := 0
	for i < rs.len && f(rs[i]) {
		i++
	}
	return rs[i..].string()
}

pub fn str_trim_right_func(s string, f fn (rune) bool) string {
	rs := s.runes()
	mut j := rs.len
	for j > 0 && f(rs[j - 1]) {
		j--
	}
	return rs[..j].string()
}

pub fn str_trim_func(s string, f fn (rune) bool) string {
	return str_trim_right_func(str_trim_left_func(s, f), f)
}

pub fn str_fields_func(s string, f fn (rune) bool) []string {
	mut out := []string{}
	mut cur := []rune{}
	for r in s.runes() {
		if f(r) {
			if cur.len > 0 {
				out << cur.string()
				cur.clear()
			}
		} else {
			cur << r
		}
	}
	if cur.len > 0 {
		out << cur.string()
	}
	return out
}

// str_index_func returns the byte index of the first rune satisfying f.
pub fn str_index_func(s string, f fn (rune) bool) int {
	mut i := 0
	for r in s.runes() {
		if f(r) {
			return i
		}
		i += r.length_in_bytes()
	}
	return -1
}

pub fn str_last_index_func(s string, f fn (rune) bool) int {
	mut last := -1
	mut i := 0
	for r in s.runes() {
		if f(r) {
			last = i
		}
		i += r.length_in_bytes()
	}
	return last
}

pub fn str_index_any(s string, chars string) int {
	if chars == '' {
		return -1
	}
	set := chars.runes()
	mut i := 0
	for r in s.runes() {
		if r in set {
			return i
		}
		i += r.length_in_bytes()
	}
	return -1
}

pub fn str_split_after(s string, sep string) []string {
	if sep == '' {
		return s.split('').map(it)
	}
	mut out := []string{}
	mut rest := s
	for {
		i := rest.index(sep) or { break }
		out << rest[..i + sep.len]
		rest = rest[i + sep.len..]
	}
	out << rest
	return out
}

// str_replace_n is strings.Replace with a run-time count (n < 0: all).
pub fn str_replace_n(s string, old string, new string, n int) string {
	if n < 0 {
		return s.replace(old, new)
	}
	mut out := s
	mut res := ''
	mut k := 0
	for k < n {
		if old == '' {
			break
		}
		i := out.index(old) or { break }
		res += out[..i] + new
		out = out[i + old.len..]
		k++
	}
	return res + out
}

pub fn lookup_env(key string) (string, bool) {
	if v := os.getenv_opt(key) {
		return v, true
	}
	return '', false
}

pub fn mkdir_temp(dir string, pattern string) !string {
	base := if dir == '' { os.temp_dir() } else { dir }
	for i in 0 .. 10000 {
		name := pattern.replace('*', '') + (u64(time.now().unix_nano()) + u64(i)).str()
		p := os.join_path(base, name)
		if !os.exists(p) {
			os.mkdir(p)!
			return p
		}
	}
	return error('mkdirtemp: cannot create directory')
}

pub fn is_not_exist(e IError) bool {
	if e is none {
		return false
	}
	m := e.msg()
	return m.contains('no such file') || m.contains('does not exist') || m.contains('not exist')
		|| m.contains('No such file')
}

pub fn is_exist(e IError) bool {
	if e is none {
		return false
	}
	m := e.msg()
	return m.contains('file exists') || m.contains('already exists')
}

pub fn parse_bool(s string) !bool {
	match s {
		'1', 't', 'T', 'true', 'TRUE', 'True' { return true }
		'0', 'f', 'F', 'false', 'FALSE', 'False' { return false }
		else { return error('strconv.ParseBool: parsing ' + str_quote_go(s) + ': invalid syntax') }
	}
}

fn str_quote_go(s string) string {
	return '"' + s.replace('\\', '\\\\').replace('"', '\\"') + '"'
}

pub fn setenv(key string, val string) ! {
	if os.setenv(key, val, true) != 0 {
		return error('setenv: invalid argument')
	}
}

pub fn unsetenv(key string) ! {
	if os.unsetenv(key) != 0 {
		return error('unsetenv: invalid argument')
	}
}

// atoi is strconv.Atoi with Go's error text.
pub fn atoi(s string) !int {
	v := parse_int(s, 10, 64) or { return error(err.msg().replace('strconv.ParseInt', 'strconv.Atoi')) }
	return int(v)
}

// non_nil gives an empty slice a backing array so it is not Go-nil.
pub fn non_nil[T](a []T) []T {
	if isnil(a.data) {
		return empty[T]()
	}
	return a
}

// log_print writes a line in the standard log format (LstdFlags) to stderr.
pub fn log_print(msg string) {
	t := time.now()
	mut line := '${t.year:04d}/${t.month:02d}/${t.day:02d} ${t.hour:02d}:${t.minute:02d}:${t.second:02d} ' + msg
	if !line.ends_with('\n') {
		line += '\n'
	}
	eprint(line)
}

pub fn log_fatal(msg string) {
	log_print(msg)
	exit(1)
}

pub fn log_panic(msg string) {
	log_print(msg)
	panic(msg)
}

// debug_stack stands in for runtime/debug.Stack: V has no goroutine traces.
pub fn debug_stack() []u8 {
	return 'goroutine 1 [running]:\n\t(stack trace unavailable in go2v)\n'.bytes()
}

// ---- os.File: an unbuffered file descriptor, like Go's *os.File ----

fn C.open(&char, int, ...int) int
fn C.close(int) int
fn C.read(int, voidptr, usize) isize
fn C.write(int, voidptr, usize) isize
fn C.fsync(int) int
fn C.fchmod(int, u32) int
fn C.lseek(int, i64, int) i64
fn C.pread(int, voidptr, usize, i64) isize
fn C.pwrite(int, voidptr, usize, i64) isize
fn C.getpid() int
fn C.rename(&char, &char) int

pub const o_rdonly = 0
pub const o_wronly = 1
pub const o_rdwr = 2
pub const o_create = 0o100
pub const o_excl = 0o200
pub const o_trunc = 0o1000
pub const o_append = 0o2000
pub const o_sync = 0o4010000

@[heap]
// FsFile is io/fs.File (os.File implements it).
pub interface FsFile {
	stat() !FileInfo
mut:
	read(mut p []u8) !int
	close() !
}

pub struct File {
pub mut:
	fd     int
	name   string
	closed bool
}

// errno_text is strerror in Go's spelling (lowercase first letter).
fn errno_text() string {
	m := os.posix_get_error_msg(C.errno)
	if m.len > 0 && m[0] >= `A` && m[0] <= `Z` {
		return m[..1].to_lower() + m[1..]
	}
	return m
}

fn path_err(op string, path string) IError {
	return error('${op} ${path}: ${errno_text()}')
}

pub fn os_open_file(name string, flag int, perm u32) !&File {
	fd := C.open(&char(name.str), flag | 0o2000000, int(perm)) // O_CLOEXEC
	if fd < 0 {
		return path_err('open', name)
	}
	return &File{
		fd:   fd
		name: name
	}
}

pub fn os_open(name string) !&File {
	return os_open_file(name, o_rdonly, 0)
}

pub fn os_create(name string) !&File {
	return os_open_file(name, o_rdwr | o_create | o_trunc, 0o666)
}

// os_create_temp follows os.CreateTemp: the last `*` in pattern is replaced
// by a random string (appended when there is none).
pub fn os_create_temp(dir string, pattern string) !&File {
	d := if dir == '' { os.temp_dir() } else { dir }
	mut prefix := pattern
	mut suffix := ''
	if i := pattern.last_index('*') {
		prefix = pattern[..i]
		suffix = pattern[i + 1..]
	}
	for try in 0 .. 10000 {
		r := (u64(time.now().unix_nano()) + u64(try) * 7919) % 4294967296
		name := os.join_path(d, prefix + r.str() + suffix)
		f := os_open_file(name, o_rdwr | o_create | o_excl, 0o600) or {
			if err.msg().ends_with('file exists') {
				continue
			}
			return err
		}
		return f
	}
	return error('open ${os.join_path(d, pattern)}: file exists')
}

pub fn stdin_file() &File {
	return &File{
		fd:   0
		name: '/dev/stdin'
	}
}

pub fn stdout_file() &File {
	return &File{
		fd:   1
		name: '/dev/stdout'
	}
}

pub fn stderr_file() &File {
	return &File{
		fd:   2
		name: '/dev/stderr'
	}
}

fn (f &File) check(op string) ! {
	if isnil(f) {
		return error('invalid argument')
	}
	if f.closed {
		return error('${op} ${f.name}: file already closed')
	}
}

pub fn (f &File) name() string {
	return f.name
}

pub fn (f &File) fd() usize {
	return usize(f.fd)
}

pub fn (mut f File) read(mut p []u8) !int {
	f.check('read')!
	if p.len == 0 {
		return 0
	}
	n := C.read(f.fd, p.data, usize(p.len))
	if n < 0 {
		return path_err('read', f.name)
	}
	if n == 0 {
		return error('EOF')
	}
	return int(n)
}

// read_at mirrors os.File.ReadAt (a short read at end of file returns
// the bytes read; EOF only when none were).
pub fn (mut f File) read_at(mut p []u8, off i64) !int {
	f.check('read')!
	mut got := 0
	for got < p.len {
		n := C.pread(f.fd, unsafe { &u8(p.data) + got }, usize(p.len - got), off + got)
		if n < 0 {
			return path_err('read', f.name)
		}
		if n == 0 {
			break
		}
		got += int(n)
	}
	if got == 0 && p.len > 0 {
		return error('EOF')
	}
	return got
}

pub fn (mut f File) write(p []u8) !int {
	f.check('write')!
	mut off := 0
	for off < p.len {
		n := C.write(f.fd, unsafe { &u8(p.data) + off }, usize(p.len - off))
		if n < 0 {
			return path_err('write', f.name)
		}
		off += int(n)
	}
	return off
}

pub fn (mut f File) write_at(p []u8, off i64) !int {
	f.check('write')!
	mut done := 0
	for done < p.len {
		n := C.pwrite(f.fd, unsafe { &u8(p.data) + done }, usize(p.len - done), off + done)
		if n < 0 {
			return path_err('write', f.name)
		}
		done += int(n)
	}
	return done
}

pub fn (mut f File) truncate(size i64) ! {
	f.check('truncate')!
	if C.ftruncate(f.fd, u64(size)) != 0 {
		return path_err('truncate', f.name)
	}
}

pub fn (mut f File) write_string(s string) !int {
	return f.write(s.bytes())
}

pub fn (mut f File) seek(offset i64, whence int) !i64 {
	f.check('seek')!
	r := C.lseek(f.fd, offset, whence)
	if r < 0 {
		return path_err('seek', f.name)
	}
	return r
}

pub fn (mut f File) sync() ! {
	f.check('sync')!
	if C.fsync(f.fd) != 0 {
		return path_err('sync', f.name)
	}
}

pub fn (mut f File) chmod(mode u32) ! {
	f.check('chmod')!
	if C.fchmod(f.fd, mode & 0o7777) != 0 {
		return path_err('chmod', f.name)
	}
}

pub fn (mut f File) close() ! {
	if isnil(f) {
		return error('invalid argument')
	}
	if f.closed {
		return error('close ${f.name}: file already closed')
	}
	f.closed = true
	if C.close(f.fd) != 0 {
		return path_err('close', f.name)
	}
}

pub fn getpid() int {
	return C.getpid()
}

pub fn os_rename(from string, to string) ! {
	if C.rename(&char(from.str), &char(to.str)) != 0 {
		return error('rename ${from} ${to}: ${errno_text()}')
	}
}

// RuntimeFunc is runtime.Func (go2v has no PC tables: func_for_pc is nil).
pub struct RuntimeFunc {
pub:
	name string
}

pub fn func_for_pc(pc usize) &RuntimeFunc {
	// no PC tables: an unnamed func (Go callers read .Name() unchecked)
	return &RuntimeFunc{}
}

pub fn getwd() !string {
	return os.getwd()
}

pub fn user_home_dir() !string {
	h := os.getenv('HOME')
	if h == '' {
		return error('\$HOME is not defined')
	}
	return h
}

// user_cache_dir is os.UserCacheDir (Unix rules).
pub fn user_cache_dir() !string {
	if d := os.getenv_opt('XDG_CACHE_HOME') {
		if d != '' {
			return d
		}
	}
	h := user_home_dir()!
	$if macos {
		return h + '/Library/Caches'
	}
	return h + '/.cache'
}

// user_config_dir is os.UserConfigDir (Unix rules).
pub fn user_config_dir() !string {
	if d := os.getenv_opt('XDG_CONFIG_HOME') {
		if d != '' {
			return d
		}
	}
	h := user_home_dir()!
	$if macos {
		return h + '/Library/Application Support'
	}
	return h + '/.config'
}

// ---- io/fs.FileInfo, io/fs.DirEntry and FileMode ----

pub const mode_dir = u32(1) << 31
pub const mode_symlink = u32(1) << 27
pub const mode_device = u32(1) << 26
pub const mode_named_pipe = u32(1) << 25
pub const mode_socket = u32(1) << 24
pub const mode_char_device = u32(1) << 21
pub const mode_type = mode_dir | mode_symlink | u32(1) << 25 | u32(1) << 24 | u32(1) << 26 | u32(1) << 21 | u32(1) << 19

pub struct FileInfo {
pub:
	name       string
	size       i64
	mode       u32
	mtime_sec  i64
	mtime_nsec i64
	st         &go_syscall.Statt = unsafe { nil } // Sys()
}

// sys is fs.FileInfo.Sys: a *syscall.Stat_t for stat results.
pub fn (fi FileInfo) sys() Any {
	if isnil(fi.st) {
		return Any(Empty{})
	}
	return Any(fi.st)
}

pub fn (fi FileInfo) is_dir() bool {
	return fi.mode & mode_dir != 0
}

pub struct DirEntry {
pub:
	name string
	mode u32 // type bits only, like Go's DirEntry.Type
	path string
}

pub fn (d DirEntry) is_dir() bool {
	return d.mode & mode_dir != 0
}

pub fn (d DirEntry) info() !FileInfo {
	return os_lstat(d.path)
}

fn go_mode(st os.Stat) u32 {
	mut m := st.mode & 0o777
	match st.get_filetype() {
		.directory { m |= mode_dir }
		.symbolic_link { m |= mode_symlink }
		.block_device { m |= mode_device }
		.character_device { m |= mode_device | mode_char_device }
		.fifo { m |= mode_named_pipe }
		.socket { m |= mode_socket }
		else {}
	}
	if st.mode & 0o4000 != 0 {
		m |= u32(1) << 23
	}
	if st.mode & 0o2000 != 0 {
		m |= u32(1) << 22
	}
	if st.mode & 0o1000 != 0 {
		m |= u32(1) << 20
	}
	return m
}

fn base_name(path string) string {
	mut p := path
	for p.len > 1 && p.ends_with('/') {
		p = p[..p.len - 1]
	}
	if i := p.last_index('/') {
		if p.len > 1 {
			return p[i + 1..]
		}
	}
	return p
}

fn info_of(path string, st os.Stat) FileInfo {
	return FileInfo{
		name:      base_name(path)
		size:      i64(st.size)
		mode:      go_mode(st)
		mtime_sec: st.mtime
		st:        &go_syscall.Statt{
			dev:   st.dev
			ino:   st.inode
			nlink: st.nlink
			mode:  st.mode
			uid:   st.uid
			gid:   st.gid
			rdev:  st.rdev
			size:  i64(st.size)
			atim:  go_syscall.Timespec{
				sec: st.atime
			}
			mtim:  go_syscall.Timespec{
				sec: st.mtime
			}
			ctim:  go_syscall.Timespec{
				sec: st.ctime
			}
		}
	}
}

pub fn os_stat(path string) !FileInfo {
	st := os.stat(path) or { return error('stat ${path}: ${errno_text()}') }
	return info_of(path, st)
}

pub fn os_lstat(path string) !FileInfo {
	st := os.lstat(path) or { return error('lstat ${path}: ${errno_text()}') }
	return info_of(path, st)
}

pub fn (f &File) stat() !FileInfo {
	f.check('stat')!
	return os_stat(f.name)
}

// read_dir is File.ReadDir (n is ignored: the whole directory is read).
pub fn (f &File) read_dir(n int) ![]DirEntry {
	return os_read_dir(f.name)
}

pub fn os_read_dir(dir string) ![]DirEntry {
	if !os.is_dir(dir) {
		if !os.exists(dir) {
			return error('open ${dir}: no such file or directory')
		}
		return error('readdirent ${dir}: not a directory')
	}
	mut names := os.ls(dir) or { return error('open ${dir}: ${errno_text()}') }
	names.sort()
	mut out := []DirEntry{cap: names.len}
	for n in names {
		p := os.join_path(dir, n)
		mut m := u32(0)
		if st := os.lstat(p) {
			m = go_mode(st) & mode_type
		}
		out << DirEntry{
			name: n
			mode: m
			path: p
		}
	}
	return out
}

// file_mode_str is FileMode.String: type letters then rwx bits.
pub fn file_mode_str(m u32) string {
	letters := 'dalTLDpSugct?'
	mut b := []u8{}
	for i, c in letters {
		if m & (u32(1) << (31 - i)) != 0 {
			b << c
		}
	}
	if b.len == 0 {
		b << `-`
	}
	rwx := 'rwxrwxrwx'
	for i, c in rwx {
		if m & (u32(1) << (8 - i)) != 0 {
			b << c
		} else {
			b << `-`
		}
	}
	return b.bytestr()
}

fn C.mkdir(&char, u32) int

// write_file is os.WriteFile: perm (before umask) applies to new files.
pub fn write_file(name string, data []u8, perm u32) ! {
	mut f := os_open_file(name, o_wronly | o_create | o_trunc, perm)!
	f.write(data) or {
		f.close() or {}
		return err
	}
	f.close()!
}

pub fn mkdir(path string, perm u32) ! {
	if C.mkdir(&char(path.str), perm) != 0 {
		return error('mkdir ${path}: ${errno_text()}')
	}
}

// mkdir_all is os.MkdirAll: nil when path already is a directory.
pub fn mkdir_all(path string, perm u32) ! {
	if os.is_dir(path) {
		return
	}
	if os.exists(path) {
		return error('mkdir ${path}: not a directory')
	}
	mut p := path
	for p.len > 1 && p.ends_with('/') {
		p = p[..p.len - 1]
	}
	if i := p.last_index('/') {
		if i > 0 {
			mkdir_all(p[..i], perm)!
		}
	}
	mkdir(p, perm) or {
		if os.is_dir(p) {
			return
		}
		return err
	}
}

// Stringer is fmt.Stringer (Go String methods translate to str).
pub interface Stringer {
	str() string
	go2v_stringer() // see stringerOnly in transpiler.go
}

// parse_hex reads a hexadecimal count (HTTP chunk sizes); -1 when invalid.
pub fn parse_hex(s string) i64 {
	if s.len == 0 {
		return -1
	}
	mut n := i64(0)
	for c in s {
		d := if c >= `0` && c <= `9` {
			i64(c - `0`)
		} else if c >= `a` && c <= `f` {
			i64(c - `a` + 10)
		} else if c >= `A` && c <= `F` {
			i64(c - `A` + 10)
		} else {
			return -1
		}
		n = n * 16 + d
	}
	return n
}

// constant_time_compare is crypto/subtle.ConstantTimeCompare.
pub fn constant_time_compare(x []u8, y []u8) int {
	if x.len != y.len {
		return 0
	}
	mut v := u8(0)
	for i in 0 .. x.len {
		v |= x[i] ^ y[i]
	}
	return if v == 0 { 1 } else { 0 }
}

// maps_copy is maps.Copy.
pub fn maps_copy[K, V](mut dst map[K]V, src map[K]V) {
	for k, v in src {
		dst[k] = v
	}
}

// Partial carries Go result values returned together with a non-nil
// error (a short io.ReadFull keeps its byte count). V results hold either
// values or an error, so the values ride inside the error; callers that
// bind them unwrap with partial_val / partial_err.
pub struct Partial {
pub:
	// behind a pointer: IError == would otherwise instantiate == over every
	// Any implementer (strings.Builder's breaks the C build)
	vals &PartialVals
	err  IError
}

pub struct PartialVals {
pub:
	vals []Any
}

pub fn (p Partial) msg() string {
	return p.err.msg()
}

pub fn (p Partial) code() int {
	return p.err.code()
}

// pany boxes v (any expression, not only an lvalue) as Any.
pub fn pany[T](v T) Any {
	return Any(v)
}

// partial wraps the result values vals with err (err must be non-nil).
pub fn partial(vals []Any, err IError) IError {
	return IError(Partial{
		vals: &PartialVals{
			vals: vals
		}
		err:  err
	})
}

// partial_err is the Go error behind e.
pub fn partial_err(e IError) IError {
	if e is Partial {
		return e.err
	}
	return e
}

// partial_val is result value i carried by e, or zero when e carries none.
pub fn partial_val[T](e IError, i int, zero T) T {
	if e is Partial {
		if i < e.vals.vals.len && is_type[T](e.vals.vals[i]) {
			return unbox[T](e.vals.vals[i])
		}
	}
	return zero
}

// unsafe_string is unsafe.String: a string sharing the n bytes at p.
pub fn unsafe_string(p &u8, n int) string {
	return unsafe { tos(p, n) }
}

// unsafe_slice is unsafe.Slice: a slice header over n elements at p that
// never frees, grows or reallocates the borrowed memory.
pub fn unsafe_slice[T](p &T, n int) []T {
	if n == 0 {
		return []T{}
	}
	return unsafe {
		array{
			data:         voidptr(p)
			len:          n
			cap:          n
			element_size: int(sizeof(T))
			flags:        .noslices | .noshrink | .nogrow | .nofree
		}
	}
}

// slice_data is unsafe.SliceData.
pub fn slice_data[T](s []T) &T {
	return unsafe { &T(s.data) }
}

// sort_find is sort.Find.
pub fn sort_find(n int, cmp fn (int) int) (int, bool) {
	mut i, mut j := 0, n
	for i < j {
		h := int(u32(i + j) >> 1)
		if cmp(h) > 0 {
			i = h + 1
		} else {
			j = h
		}
	}
	return i, i < n && cmp(i) == 0
}

// star_arg reads a `*` width or precision argument.
fn star_arg(a Any) int {
	if a is int {
		return a
	}
	if a is i64 {
		return int(a)
	}
	if a is u64 {
		return int(a)
	}
	return 0
}

// math/rand top-level functions (V's default generator, seeded at start).
pub fn rand_intn(n int) int {
	if n <= 0 {
		panic('invalid argument to Intn')
	}
	return rand.intn(n) or { 0 }
}

pub fn rand_int() int {
	return rand.int() & 0x7fffffff
}

pub fn rand_int63() i64 {
	return rand.i64() & 0x7fffffffffffffff
}

// rand_u64 is math/rand.Uint64.
pub fn rand_u64() u64 {
	return rand.u64()
}

pub fn rand_f64() f64 {
	return rand.f64()
}

// buf_write_u8 is bytes.Buffer.WriteByte (always a nil error).
pub fn buf_write_u8(mut b strings.Builder, c u8) IError {
	b.write_u8(c)
	return none
}

// Go2vPtrBoxBuilder holds a *bytes.Buffer / *strings.Builder in an
// interface (V's Builder is an array alias, which breaks interface
// equality codegen when stored directly).
pub struct Go2vPtrBoxBuilder {
pub mut:
	p &strings.Builder = unsafe { nil }
}

pub fn (mut b Go2vPtrBoxBuilder) write(p []u8) !int {
	return b.p.write(p)
}

pub fn (mut b Go2vPtrBoxBuilder) write_string(s string) !int {
	b.p.write_string(s)
	return s.len
}

pub fn (mut b Go2vPtrBoxBuilder) write_byte(c u8) ! {
	b.p.write_u8(c)
}

pub fn (mut b Go2vPtrBoxBuilder) write_rune(r rune) !int {
	s := r.str()
	b.p.write_string(s)
	return s.len
}

pub fn (b Go2vPtrBoxBuilder) str() string {
	return b.p.bytestr()
}

// read consumes from the front, as bytes.Buffer.Read does.
pub fn (mut b Go2vPtrBoxBuilder) read(mut p []u8) !int {
	if b.p.len == 0 {
		if p.len == 0 {
			return 0
		}
		return error('EOF')
	}
	n := if p.len < b.p.len { p.len } else { b.p.len }
	for i in 0 .. n {
		p[i] = (*b.p)[i]
	}
	unsafe { b.p.delete_many(0, n) }
	return n
}

pub fn (b Go2vPtrBoxBuilder) go2v_stringer() {}

// crypto_rand_read is crypto/rand.Read: fills b from the OS CSPRNG.
pub fn crypto_rand_read(b []u8) !int {
	os_random(b)!
	return b.len
}

#include <sys/random.h>

fn C.getrandom(voidptr, usize, u32) isize

// os_random fills b with getrandom(2) (not V's crypto.rand, whose quoted
// C header makes V 0.5.3 compile the program as one C unit).
pub fn os_random(b []u8) ! {
	mut off := 0
	for off < b.len {
		n := C.getrandom(unsafe { &u8(b.data) + off }, usize(b.len - off), 0)
		if n < 0 {
			if C.errno == C.EINTR {
				continue
			}
			return error('getrandom failed')
		}
		off += int(n)
	}
}

pub struct CryptoRandReader {}

pub fn (mut r CryptoRandReader) read(mut p []u8) !int {
	return crypto_rand_read(p)
}

pub fn crypto_rand_reader() &CryptoRandReader {
	return &CryptoRandReader{}
}

// OsSignal is os.Signal (syscall.Signal values implement it).
pub interface OsSignal {
	go2v_signal_num() int
	str() string
}

// OsProcess is os.Process.
@[heap]
pub struct OsProcess {
pub mut:
	pid int
	vp  &os.Process = unsafe { nil }
}

pub fn (p &OsProcess) kill() ! {
	if isnil(p.vp) {
		C.kill(p.pid, 9)
		return
	}
	mut vp := p.vp
	vp.signal_kill()
}

pub fn (p &OsProcess) signal(sig OsSignal) ! {
	if C.kill(p.pid, sig.go2v_signal_num()) != 0 {
		return error('os: process already finished')
	}
}

pub fn (p &OsProcess) release() ! {}

pub fn (mut p OsProcess) wait() !&OsProcessState {
	if isnil(p.vp) {
		return error('os: process not started by this program')
	}
	p.vp.wait()
	return &OsProcessState{
		pid_:  p.pid
		code:  if p.vp.status == .aborted { -1 } else { p.vp.code }
		state: p.vp.status == .exited
	}
}

pub fn find_process(pid int) !&OsProcess {
	return &OsProcess{
		pid: pid
	}
}

// OsProcessState is os.ProcessState.
pub struct OsProcessState {
pub mut:
	pid_  int
	code  int
	state bool // exited normally
}

pub fn (s &OsProcessState) exit_code() int {
	if isnil(s) {
		return -1
	}
	return s.code
}

pub fn (s &OsProcessState) success() bool {
	return s.code == 0
}

pub fn (s &OsProcessState) exited() bool {
	return s.state
}

pub fn (s &OsProcessState) pid() int {
	return s.pid_
}

pub fn (s &OsProcessState) str() string {
	if !s.state {
		return 'signal: killed'
	}
	return 'exit status ${s.code}'
}

fn C.kill(pid int, sig int) int

// environ is os.Environ: KEY=value strings.
// environ is os.Environ: the raw environment in order (no map round trip).
pub fn environ() []string {
	mut r := []string{}
	start := &&char(voidptr(C.environ))
	for i := 0; true; i++ {
		x := unsafe { start[i] }
		if x == 0 {
			break
		}
		r << unsafe { cstring_to_vstring(x) }
	}
	return r
}

// lock_os_thread is runtime.LockOSThread/UnlockOSThread: V threads are OS
// threads already, so there is nothing to pin.
pub fn lock_os_thread() {}

// slice_at_least returns s, panicking like Go's slice-to-array conversion
// when it is shorter than n.
pub fn slice_at_least[T](s []T, n int) []T {
	if s.len < n {
		panic('runtime error: cannot convert slice with length ${s.len} to array or pointer to array with length ${n}')
	}
	return s
}

// RuntimeCleanup is runtime.Cleanup. go2v runs no cleanups: V's GC has no
// finalizer hook here, so AddCleanup only keeps Go's API.
pub struct RuntimeCleanup {}

pub fn (c RuntimeCleanup) stop() {}

pub fn add_cleanup() RuntimeCleanup {
	return RuntimeCleanup{}
}

// os_expand mirrors Go's os.Expand: $var and ${var} are replaced by mapping(var).
pub fn os_expand(s string, mapping fn (string) string) string {
	mut buf := []u8{}
	mut i := 0
	for j := 0; j < s.len; j++ {
		if s[j] == `$` && j + 1 < s.len {
			buf << s[i..j].bytes()
			name, w := os_expand_shell_name(s[j + 1..])
			if name == '' && w > 0 {
				// invalid syntax: eat the characters
			} else if name == '' {
				buf << s[j]
			} else {
				buf << mapping(name).bytes()
			}
			j += w
			i = j + 1
		}
	}
	if i == 0 {
		return s
	}
	buf << s[i..].bytes()
	return buf.bytestr()
}

fn os_expand_is_special(c u8) bool {
	return c in [`*`, `#`, `$`, `@`, `!`, `?`, `-`] || (c >= `0` && c <= `9`)
}

fn os_expand_is_alnum(c u8) bool {
	return c == `_` || (c >= `0` && c <= `9`) || (c >= `a` && c <= `z`) || (c >= `A` && c <= `Z`)
}

fn os_expand_shell_name(s string) (string, int) {
	if s[0] == `{` {
		if s.len > 2 && os_expand_is_special(s[1]) && s[2] == `}` {
			return s[1..2], 3
		}
		for i := 1; i < s.len; i++ {
			if s[i] == `}` {
				if i == 1 {
					return '', 2
				}
				return s[1..i], i + 1
			}
		}
		return '', 1
	}
	if os_expand_is_special(s[0]) {
		return s[0..1], 1
	}
	mut i := 0
	for i < s.len && os_expand_is_alnum(s[i]) {
		i++
	}
	return s[..i], i
}

// err_not_exist is os.ErrNotExist / fs.ErrNotExist.
pub const err_not_exist = error('file does not exist')

pub const err_skip_dir = error('skip this directory')

pub const err_skip_all = error('skip everything and stop the walk')

pub const err_closed = error('file already closed')

pub const err_exist = error('file already exists')

pub const err_invalid = error('invalid argument')

pub const err_permission = error('permission denied')

struct SeqAcc[T] {
mut:
	items []T
}

// seq_collect runs a Go push iterator (iter.Seq body) to completion and
// returns its values: go2v lowers iter.Seq[T] to []T.
pub fn seq_collect[T](f fn (fn (T) bool)) []T {
	mut acc := &SeqAcc[T]{}
	f(fn [mut acc] [T](x T) bool {
		acc.items << x
		return true
	})
	return acc.items
}

pub struct SeqPair[K, V] {
pub:
	k K
	v V
}

struct Seq2Acc[K, V] {
mut:
	items []SeqPair[K, V]
}

// seq2_collect runs an iter.Seq2-shaped push iterator eagerly.
pub fn seq2_collect[K, V](f fn (fn (K, V) bool)) []SeqPair[K, V] {
	mut acc := &Seq2Acc[K, V]{}
	f(fn [mut acc] [K, V](k K, v V) bool {
		acc.items << SeqPair[K, V]{k, v}
		return true
	})
	return acc.items
}

struct Seq0Acc {
mut:
	n int
}

// seq0_collect runs a func(yield func() bool) iterator eagerly.
pub fn seq0_collect(f fn (fn () bool)) []int {
	mut acc := &Seq0Acc{}
	f(fn [mut acc] () bool {
		acc.n++
		return true
	})
	return []int{len: acc.n}
}

// ErrV boxes an error slot of a multi-value result (V rejects IError
// inside a multi-return).
pub struct ErrV {
pub:
	e IError = IError(none)
}

// slice_from_raw builds a slice over existing memory (Go's
// *(*[]T)(unsafe.Pointer(&sliceHeader{...})) idiom).
pub fn slice_from_raw[T](data voidptr, len int, cap int) []T {
	mut a := []T{}
	unsafe {
		a.data = data
		a.len = len
		a.cap = cap
	}
	return a
}

// callers mirrors runtime.Callers: no stack introspection in V.
pub fn callers(skip int, pc []usize) int {
	return 0
}

// keep_alive mirrors runtime.KeepAlive (V's GC is conservative).
pub fn keep_alive[T](x T) {}

// seq_call calls a lowered iter.Seq (a slice) with yield.
pub fn seq_call[T](s []T, yield fn (T) bool) {
	for x in s {
		if !yield(x) {
			return
		}
	}
}

// json_type_param_unsupported stands in for json decoding into a type
// parameter (the helpers are generated per concrete type).
pub fn json_type_param_unsupported() ! {
	return error('json: go2v cannot decode into a type parameter')
}

// runtime_stack mirrors runtime.Stack: no traceback is available.
pub fn runtime_stack(buf []u8, all bool) int {
	return 0
}

// pmap_copy is maps.Copy for PMaps.
pub fn pmap_copy[K, V](mut dst PMap[K, V], src &PMap[K, V]) {
	if isnil(src) {
		return
	}
	for p, k in src.keys {
		dst.set(k, src.vals[p])
	}
}

// pmap_clone is maps.Clone for PMaps (nil stays nil).
pub fn pmap_clone[K, V](m &PMap[K, V]) &PMap[K, V] {
	if isnil(m) {
		return m
	}
	mut out := new_pmap[K, V]()
	for p, k in m.keys {
		out.set(k, m.vals[p])
	}
	return out
}

// pmap_plain copies m into a plain V map (a PMap passed to a generic map[K]V param).
pub fn pmap_plain[K, V](m &PMap[K, V]) map[K]V {
	mut out := map[K]V{}
	if isnil(m) {
		return out
	}
	for p, k in m.keys {
		out[k] = m.vals[p]
	}
	return out
}

// Cell reinterprets memory as a T (see transpiler/cells.go).
pub struct Cell[T] {
pub mut:
	v T
}

// new_cell heap-allocates a Cell: boxes of type-parameter variables
// (generic struct literals in generic closures only get their first instance).
pub fn new_cell[T](v T) &Cell[T] {
	return &Cell[T]{v: v}
}

// cell_ptr is &c.v (V's cgen spells `&c.v` as `&&c->v` for a pointer T in
// some instances).
pub fn cell_ptr[T](c &Cell[T]) &T {
	return unsafe { &c.v }
}

// any_of is Any(x) for a type-parameter value (see transpiler anyFrom).
pub fn any_of[T](x T) Any {
	return Any(x)
}

// any_is is `x.(T)`'s ok for a type parameter T (an interface T matches
// any non-nil value: go2v cannot check method sets at run time).
pub fn any_is[T](x Any) bool {
	$if T is $interface {
		return x !is Nil
	} $else {
		return any_tix(x) == typeof[T]().idx
	}
}

// any_as_or is `v, _ := x.(T)` for a type parameter T.
pub fn any_as_or[T](x Any) T {
	if any_is[T](x) {
		return any_as[T](x)
	}
	return zero_b3[T]()
}

// any_as is `x.(T)` for a type parameter T (after any_is).
pub fn any_as[T](x Any) T {
	$if T is $interface {
		return unsafe { *(&T(voidptr(&x))) } // exact for T == Any
	} $else {
		return unsafe { (&Cell[T](ikey(x))).v } // (&T(p) is a value cast for aliases)
	}
}

// dup heap-copies x behind a voidptr (sized by T: V sizes a generic-typed
// local by its last instance).
pub fn dup[T](x T) voidptr {
	mut c := unsafe { x }
	return unsafe { memdup(voidptr(&c), int(sizeof(T))) }
}

// load_as reads back a value go2v.dup stored behind p; the second argument
// only names the type (generic interface parameters erased to voidptr).
pub fn load_as[X](p voidptr, _ X) X {
	return unsafe { *(&X(p)) }
}

// raw_zero is an all-zero-bytes T, for temps that are overwritten before
// use (V cannot render a generic struct's `= none` field default).
pub fn raw_zero[T]() T {
	return unsafe { *(&T(vcalloc(int(sizeof(T))))) }
}

// any_ptr is Any(p) for a pointer to a type parameter: the explicit type
// argument instantiates per T (V types `&cell.v` by the first instance).
pub fn any_ptr[T](p &T) Any {
	return Any(p)
}

// any_tix is x.type_idx(): the V type index of the value in x. (V 0.5.3
// stores a global type hash in the interface and lowers type_idx() to a
// binary search, so the old per-local-number cache is gone.)
pub fn any_tix(x Any) int {
	return tix_hook(x)
}

// tix_hook: V 0.5.3 qualifies implementer names of an interface's
// type_idx() table with the calling module, so in module go2v the indexes
// of main's types are wrong; main installs its own lookup at startup.
__global tix_hook = fn (x Any) int {
	return x.type_idx()
}

pub fn set_tix_hook(f fn (Any) int) bool {
	tix_hook = f
	return true
}

// ptr_from casts a type-erased (voidptr) field back to its pointer type.
pub fn ptr_from[T](p voidptr) T {
	mut r := unsafe { T(nil) }
	unsafe { vmemcpy(&r, &p, int(sizeof(voidptr))) }
	return r
}

// zero returns the Go zero value of a type parameter (V's T{} cannot
// build interfaces or nil pointers; a nil any is Nil).
pub fn zero[T]() T {
	$if T is $interface {
		mut z := unsafe { [1]T{} }
		if typeof[T]().idx == typeof[Any]().idx {
			n := Any(Nil{})
			unsafe { vmemcpy(&z[0], &n, int(sizeof(T))) }
		}
		return unsafe { *(&T(voidptr(&z[0]))) } // (z[0] trips V across interface instances)
	} $else $if T is $pointer {
		return unsafe { nil }
	} $else $if T is string {
		return ''
	} $else {
		return T{}
	}
}

// tp_str converts a []byte|string type-parameter value to a string.
pub fn tp_str[T](x T) string {
	$if T is $array {
		return x.bytestr()
	} $else {
		return string(x)
	}
}

// str_bytes views a []byte|string type-parameter value as bytes.
pub fn str_bytes[T](x T) []u8 {
	$if T is $array {
		return x
	} $else {
		return string(x).bytes()
	}
}

// scan_unsupported stands in for fmt.Sscan* (pointer targets cannot be written generically).
pub fn scan_unsupported() !int {
	return error('go2v: fmt.Sscan* is not supported')
}

// http_dump_unsupported stands in for net/http/httputil's Dump* helpers.
pub fn http_dump_unsupported() ![]u8 {
	return error('httputil: request/response dumps are not supported by go2v')
}

// unbox_from is unbox2 with the interface type inferred (V misparses some
// type arguments in second position).
pub fn unbox_from[T](x Any) T {
	return unsafe { *(&T(ikey(x))) }
}

// append_str appends s's bytes to b (fmt.Append*).
pub fn append_str(b []u8, s string) []u8 {
	mut r := unsafe { b }
	r << s.bytes()
	return r
}

// Root is os.Root: file operations confined to a directory. Names are
// checked lexically (absolute paths and `..` escapes are rejected); symlinks
// are not resolved.
pub struct Root {
pub mut:
	dir    string
	closed bool
}

pub fn open_root(dir string) !&Root {
	st := os_stat(dir)!
	if !st.is_dir() {
		return error('openat ${dir}: not a directory')
	}
	return &Root{
		dir: dir
	}
}

fn (r &Root) path(op string, name string) !string {
	if r.closed {
		return error('${op} ${name}: file already closed')
	}
	clean := os.norm_path(name)
	if name.starts_with('/') || clean == '..' || clean.starts_with('../') {
		return error('${op} ${name}: path escapes from parent')
	}
	return os.join_path(r.dir, name)
}

pub fn (r &Root) name() string {
	return r.dir
}

pub fn (mut r Root) close() ! {
	r.closed = true
}

pub fn (r &Root) open(name string) !&File {
	return os_open(r.path('openat', name)!)
}

pub fn (r &Root) create(name string) !&File {
	return os_create(r.path('openat', name)!)
}

pub fn (r &Root) open_file(name string, flag int, perm u32) !&File {
	return os_open_file(r.path('openat', name)!, flag, perm)
}

pub fn (r &Root) mkdir(name string, perm u32) ! {
	mkdir(r.path('mkdirat', name)!, perm)!
}

pub fn (r &Root) mkdir_all(name string, perm u32) ! {
	mkdir_all(r.path('mkdirat', name)!, perm)!
}

pub fn (r &Root) remove(name string) ! {
	p := r.path('unlinkat', name)!
	if os.is_dir(p) && !os.is_link(p) {
		os.rmdir(p) or { return error('unlinkat ${name}: directory not empty') }
		return
	}
	os.rm(p) or { return error('unlinkat ${name}: no such file or directory') }
}

pub fn (r &Root) open_root(name string) !&Root {
	return open_root(r.path('openat', name)!)
}

pub fn (r &Root) chmod(name string, mode u32) ! {
	os.chmod(r.path('chmodat', name)!, int(mode & 0o7777)) or {
		return error('chmodat ${name}: no such file or directory')
	}
}

pub fn (r &Root) remove_all(name string) ! {
	os.rmdir_all(r.path('unlinkat', name)!) or {}
}

pub fn (r &Root) rename(oldname string, newname string) ! {
	os_rename(r.path('renameat', oldname)!, r.path('renameat', newname)!)!
}

pub fn (r &Root) read_file(name string) ![]u8 {
	p := r.path('openat', name)!
	return os.read_bytes(p) or { return error('open ${name}: no such file or directory') }
}

pub fn (r &Root) write_file(name string, data []u8, perm u32) ! {
	write_file(r.path('openat', name)!, data, perm)!
}

pub fn (r &Root) stat(name string) !FileInfo {
	return os_stat(r.path('statat', name)!)
}

pub fn (r &Root) lstat(name string) !FileInfo {
	return os_lstat(r.path('lstatat', name)!)
}

// read_dir serves fs.ReadDir(root.FS(), name).
pub fn (r &Root) read_dir(name string) ![]DirEntry {
	return os_read_dir(r.path('openat', name)!)
}

pub fn is_permission(e IError) bool {
	if e is none {
		return false
	}
	m := e.msg()
	return m.contains('permission denied') || m.contains('Permission denied')
}

// opaque_encode / opaque_decode stand in for gob-encoded opaque tokens.
pub fn opaque_encode(s string) string {
	return vbase64.url_encode_str(s)
}

pub fn opaque_decode(s string) !string {
	if s == '' {
		return error('empty token')
	}
	return vbase64.url_decode_str(s)
}

// xml_unsupported stands in for encoding/xml (reflect-driven, not translated).
pub fn xml_unsupported() ! {
	return error('go2v: encoding/xml is not supported')
}

pub fn xml_marshal_unsupported() ![]u8 {
	return error('go2v: encoding/xml is not supported')
}

// ErrBox holds an `error` field of a generic struct (see errBoxField).
pub struct ErrBox {
pub mut:
	e IError = IError(none)
}

fn C.getpagesize() int
fn C.sched_yield() int

pub fn getpagesize() int {
	return C.getpagesize()
}

pub fn gosched() {
	C.sched_yield()
}

// arr_view returns a heap slice header viewing n elements at p: Go's
// (*[N]T)(unsafe.Pointer(p)) when [N]T is lowered to a V slice.
pub fn arr_view[T](p voidptr, n_ i64) voidptr {
	// Go's (*[1<<48]byte)(p) views (bbolt's mmap) exceed V's 32-bit len
	n := if n_ > i64(max_i32) { max_i32 } else { int(n_) }
	mut h := &[]T{}
	unsafe {
		*h = array{
			data:         p
			len:          n
			cap:          n
			element_size: int(sizeof(T))
			flags:        .noslices | .noshrink | .nogrow | .nofree
		}
	}
	return voidptr(h)
}

fn C._exit(int)
fn C.fflush(voidptr) int

// main_exit ends the process when Go's main returns: other threads
// (goroutines) are abandoned, as in Go.
pub fn main_exit() {
	C.fflush(unsafe { nil })
	C._exit(0)
}

// fwrite is fmt.Fprint* on a writer that is a call result (V needs a
// mutable local as the receiver of Write).
pub fn fwrite[W](w W, b []u8) {
	mut ww := w
	ww.write(b) or {}
}

// os_executable is os.Executable.
pub fn os_executable() !string {
	p := os.executable()
	if p == '' {
		return error('os: executable path unavailable')
	}
	return p
}

// pmap_from wraps a plain V map (a generic function's map[K]V result)
// as a PMap.
pub fn pmap_from[K, V](src map[K]V) &PMap[K, V] {
	mut m := &PMap[K, V]{}
	for k, v in src {
		p := mkey(k)
		unsafe {
			m.keys[p] = k
			m.vals[p] = v
		}
	}
	return m
}

// scan_words reads one line of stdin split at white space (fmt.Scanln).
pub fn scan_words() []string {
	return os.get_line().fields()
}

// scan_n is the item count fmt.Scanln reports.
pub fn scan_n(w []string, want int) int {
	return if w.len < want { w.len } else { want }
}

// conv_sb is the conversion T(x) inside a generic function whose T is
// string or []byte: V compiles every branch for every instance.
pub fn conv_sb[T, S](x S) T {
	$if T is string {
		$if S is string {
			return x
		} $else {
			return x.bytestr()
		}
	} $else {
		$if S is string {
			return x.bytes()
		} $else {
			return x.clone()
		}
	}
}

// fscanln_strs is fmt.Fscanln into string targets: reads r up to a newline
// (one byte at a time, like Go without a RuneScanner) and splits it.
pub fn fscanln_strs[R](r R, ps ...&string) !int {
	mut rr := r
	mut line := []u8{}
	mut b := []u8{len: 1}
	for {
		n := rr.read(mut b) or {
			if line.len == 0 {
				return err
			}
			break
		}
		if n == 0 {
			continue
		}
		if b[0] == `\n` {
			break
		}
		line << b[0]
	}
	words := line.bytestr().fields()
	if words.len == 0 && ps.len > 0 {
		return error('unexpected newline')
	}
	mut i := 0
	for i < ps.len && i < words.len {
		unsafe {
			*ps[i] = words[i]
		}
		i++
	}
	return i
}

// ptr_as is the pointer conversion (*T)(p) for a string or number type T.
pub fn ptr_as[T](p voidptr) &T {
	return p
}

// to_runes is []rune(s) for a type parameter s (string or []rune).
pub fn to_runes[T](s T) []rune {
	$if T is string {
		return s.runes()
	} $else $if T is []u8 {
		return s.bytestr().runes()
	} $else {
		return s
	}
}

// str_cast is string(x) for a named string type value that is a call
// result (V casts by address and may call a pointer-receiver str()).
pub fn str_cast[T](x T) string {
	return unsafe { (&Cell[string](voidptr(&x))).v }
}

// ierror_idx is the one V type index go2v uses for IError: V 0.5.3's
// typeof[IError]().idx differs from module to module.
pub fn ierror_idx() int {
	return typeof[IError]().idx
}

// ierr_eq is error == error (V 0.5.3 miscompiles == on IError literals).
pub fn ierr_eq(a IError, b IError) bool {
	if a is none || b is none {
		return a is none && b is none
	}
	if a.type_idx() != b.type_idx() {
		return false
	}
	// pointer-held errors (errors.New's *errorString) compare by identity,
	// as in Go; boxed values by V's msg/code equality. V 0.5.3's interface
	// header is { _object, u32 _typ:31 | _object_is_boxed:1 }
	ba := unsafe { *(&u32(voidptr(u64(voidptr(&a)) + u64(sizeof(voidptr))))) } >> 31
	bb := unsafe { *(&u32(voidptr(u64(voidptr(&b)) + u64(sizeof(voidptr))))) } >> 31
	if ba == 0 && bb == 0 {
		return ikey(a) == ikey(b)
	}
	return a == b
}

// err_any converts an error to any: a nil error becomes a nil any.
pub fn err_any(e IError) Any {
	if e is none {
		return Any(Nil{})
	}
	return e as Any
}

// os_read_file is os.ReadFile, with Go's error text (os.IsNotExist works).
pub fn os_read_file(name string) ![]u8 {
	return os.read_bytes(name) or {
		if !os.exists(name) {
			return error('open ' + name + ': no such file or directory')
		}
		if os.is_dir(name) {
			return error('read ' + name + ': is a directory')
		}
		return error('open ' + name + ': ' + err.msg())
	}
}

// ---- nil channels ----
// V channels are always allocated. A Go nil channel is one shared,
// never-used unbuffered channel (element size is irrelevant: nothing is
// ever transferred), so sends and receives on it block forever as in Go,
// and `ch == nil` compares against it. Generated code reads it through
// Cell[chan T] (V mangles generic `chan T` with pointer T).

__global go2v_nil_chan_v = chan u8{}

pub fn nil_chan_slot() voidptr {
	return voidptr(&go2v_nil_chan_v)
}

pub fn is_nil_chan(p voidptr) bool {
	return p == unsafe { *(&voidptr(nil_chan_slot())) }
}

// block_forever implements Go's empty `select {}`.
pub fn block_forever() {
	for {
		time.sleep(time.hour)
	}
}

// SortInterface is sort.Interface.
pub interface SortInterface {
	len() int
	less(i int, j int) bool
mut:
	swap(i int, j int)
}

// set_finalizer: runtime.SetFinalizer (finalizers never run under V's GC).
pub fn set_finalizer() {}

// BuildModule / BuildInfo: runtime/debug.Module and BuildInfo.
pub struct BuildModule {
pub mut:
	path    string
	version string
	sum     string
	replace &BuildModule = unsafe { nil }
}

pub struct BuildSetting {
pub mut:
	key   string
	value string
}

pub struct BuildInfo {
pub mut:
	go_version string
	path       string
	main       BuildModule
	deps       []&BuildModule
	settings   []BuildSetting
}

// read_build_info: no module build info is embedded in V binaries.
pub fn read_build_info() (&BuildInfo, bool) {
	return unsafe { nil }, false
}

fn C.pthread_exit(retval voidptr)

// goexit: runtime.Goexit (V threads cannot be unwound: the thread exits).
pub fn goexit() {
	C.pthread_exit(unsafe { nil })
}

// gomaxprocs: runtime.GOMAXPROCS (reports the CPU count; setting is a no-op).
pub fn gomaxprocs(n int) int {
	return runtime.nr_cpus()
}

pub fn num_cpu() int {
	return runtime.nr_cpus()
}

// map_clone_t is maps.Clone of a type-parameter map (a V map alias or a
// &PMap): V's m.clone() there binds the first instance's key/value types.
pub fn map_clone_t[T](m T) T {
	$if T is $pointer {
		return m.clone()
	} $else {
		// (a map alias is not `$map` to V's comptime)
		mut out := T{}
		for k, v in m {
			out[k] = v
		}
		return out
	}
}

// fmt_tab maps a dynamic type index to the %v formatter of that type,
// registered by the type's owning module (fmt_reg). Per-package fmt
// dispatchers for empty interfaces consult it instead of enumerating every
// boxed type of the program in each package.
__global fmt_tab = map[int]FmtFn{}

pub type FmtFn = fn (Any) string

pub fn fmt_reg(idx int, f FmtFn) {
	if idx !in fmt_tab {
		fmt_tab[idx] = f
	}
}

// fmt_any_tab formats v through its registered formatter (none: no entry).
pub fn fmt_any_tab(v Any) ?string {
	f := fmt_tab[any_tix(v)] or { return none }
	return f(v)
}

// FmtState is fmt.State. go2v's fmt never calls Format methods, so this
// only lets fmt.Formatter implementations compile.
pub interface FmtState {
	write(p []u8) !int
	width() (int, bool)
	precision() (int, bool)
	flag_(c int) bool
}

// Formatter is fmt.Formatter.
pub interface Formatter {
	format(f FmtState, verb rune)
}

// GoStringer is fmt.GoStringer.
pub interface GoStringer {
	go_string() string
}

// fmt_format_string is fmt.FormatString: the directive that produced state.
pub fn fmt_format_string(state FmtState, verb rune) string {
	mut s := '%'
	for c in '+-# 0' {
		if state.flag_(int(c)) {
			s += c.ascii_str()
		}
	}
	w, wok := state.width()
	if wok {
		s += w.str()
	}
	p, pok := state.precision()
	if pok {
		s += '.' + p.str()
	}
	return s + verb.str()
}

// PathError is fs.PathError / os.PathError. go2v's own file errors are
// plain messages, so errors.As(err, &pe) finds one only when Go code
// builds it.
pub struct PathError {
pub mut:
	op   string
	path string
	err_ IError = none
}

pub fn (e &PathError) msg() string {
	if isnil(e) {
		return '<nil>'
	}
	return e.op + ' ' + e.path + ': ' + e.err_.msg()
}

pub fn (e &PathError) code() int {
	return 0
}

pub fn (e &PathError) unwrap() IError {
	return e.err_
}

pub fn (e &PathError) timeout() bool {
	return false
}

// RuntimeError is runtime.Error (go2v panics are V panics, never values).
pub interface RuntimeError {
	msg() string
	code() int
	runtime_error()
}

// CrashOptions is runtime/debug.CrashOptions.
pub struct CrashOptions {}

// set_crash_output is debug.SetCrashOutput: V reports its own panics.
pub fn set_crash_output(f &File, opts CrashOptions) ! {}

// OsUser is os/user.User.
pub struct OsUser {
pub mut:
	uid      string
	gid      string
	username string
	name     string
	home_dir string
}

// os_user_current is os/user.Current from the environment and passwd.
pub fn os_user_current() !&OsUser {
	mut u := &OsUser{
		uid:      os.getuid().str()
		gid:      os.getgid().str()
		home_dir: os.home_dir()
	}
	lines := os.read_lines('/etc/passwd') or { []string{} }
	for l in lines {
		f := l.split(':')
		if f.len >= 7 && f[2] == u.uid {
			u.username = f[0]
			u.name = f[4].all_before(',')
			u.home_dir = f[5]
			return u
		}
	}
	u.username = os.getenv('USER')
	if u.username == '' {
		return error('user: Current requires cgo or \$USER set in environment')
	}
	return u
}


// os_pipe is os.Pipe (close-on-exec pipe ends).
pub fn os_pipe() !(&File, &File) {
	mut fds := [2]i32{}
	if C.pipe2(&fds[0], C.O_CLOEXEC) != 0 {
		return error('pipe2: ${errno_text()}')
	}
	return &File{
		fd:   fds[0]
		name: '|0'
	}, &File{
		fd:   fds[1]
		name: '|1'
	}
}

// os_new_file is os.NewFile.
pub fn os_new_file(fd usize, name string) &File {
	if i64(fd) < 0 {
		return unsafe { nil }
	}
	return &File{
		fd:   int(fd)
		name: name
	}
}

// os_same_file is os.SameFile: same device and inode.
pub fn os_same_file(a FileInfo, b FileInfo) bool {
	if isnil(a.st) || isnil(b.st) {
		return false
	}
	return a.st.dev == b.st.dev && a.st.ino == b.st.ino
}

// split_after_n is strings.SplitAfterN: each piece keeps its separator.
pub fn split_after_n(s string, sep string, n int) []string {
	if n == 0 {
		return []string{}
	}
	if sep == '' {
		mut out := []string{}
		for r in s.runes() {
			if n > 0 && out.len == n - 1 {
				break
			}
			out << r.str()
		}
		used := out.join('').len
		if used < s.len {
			out << s[used..]
		}
		return out
	}
	mut out := []string{}
	mut start := 0
	for n < 0 || out.len < n - 1 {
		i := s.index_after_(sep, start)
		if i < 0 {
			break
		}
		out << s[start..i + sep.len]
		start = i + sep.len
	}
	out << s[start..]
	return out
}

// LinkError is os.LinkError.
pub struct LinkError {
pub mut:
	op   string
	old  string
	new  string
	err_ IError = none
}

pub fn (e &LinkError) msg() string {
	if isnil(e) {
		return '<nil>'
	}
	return e.op + ' ' + e.old + ' ' + e.new + ': ' + e.err_.msg()
}

pub fn (e &LinkError) code() int {
	return 0
}

pub fn (e &LinkError) unwrap() IError {
	return e.err_
}

// to_valid_utf8 is strings.ToValidUTF8: each run of invalid bytes becomes
// one copy of rep.
pub fn to_valid_utf8(s string, rep string) string {
	mut b := strings.new_builder(s.len)
	mut invalid := false
	mut i := 0
	for i < s.len {
		c := s[i]
		if c < 0x80 {
			i++
			invalid = false
			b.write_u8(c)
			continue
		}
		n := utf8_char_len(c)
		if n > 1 && i + n <= s.len && utf8_valid_seq(s[i..i + n]) {
			b.write_string(s[i..i + n])
			i += n
			invalid = false
			continue
		}
		i++
		if !invalid {
			invalid = true
			b.write_string(rep)
		}
	}
	return b.str()
}

fn utf8_valid_seq(seq string) bool {
	n := seq.len
	mut r := u32(0)
	match n {
		2 { r = u32(seq[0] & 0x1f) }
		3 { r = u32(seq[0] & 0x0f) }
		4 { r = u32(seq[0] & 0x07) }
		else { return false }
	}
	for j in 1 .. n {
		if seq[j] & 0xc0 != 0x80 {
			return false
		}
		r = (r << 6) | u32(seq[j] & 0x3f)
	}
	mins := [u32(0), 0, 0x80, 0x800, 0x10000]
	return r >= mins[n] && r <= 0x10ffff && !(r >= 0xd800 && r <= 0xdfff)
}

// RuntimeFrame is runtime.Frame; go2v keeps no symbol table, so frames
// carry no names.
pub struct RuntimeFrame {
pub mut:
	pc       usize
	function string
	file     string
	line     int
	entry    usize
}

pub struct RuntimeFrames {
mut:
	pcs []usize
	i   int
}

pub fn callers_frames(pcs []usize) &RuntimeFrames {
	return &RuntimeFrames{
		pcs: pcs
	}
}

// next is Frames.Next: one nameless frame per pc.
pub fn (mut f RuntimeFrames) next() (RuntimeFrame, bool) {
	if f.i >= f.pcs.len {
		return RuntimeFrame{}, false
	}
	pc := f.pcs[f.i]
	f.i++
	return RuntimeFrame{
		pc: pc
	}, f.i < f.pcs.len
}

// maps_equal is maps.Equal.
// pmap_to_map copies m into a plain V map (a free fn: V instantiates
// every method of each PMap instance, and map[Point]V has no cgen) (for hand-written shim parameters).
pub fn pmap_to_map[K, V](m &PMap[K, V]) map[K]V {
	mut out := map[K]V{}
	if isnil(m) {
		return out
	}
	for p, k in m.keys {
		out[k] = m.vals[p] or { continue }
	}
	return out
}

// pmaps_equal is maps.Equal over PMaps (entries share mkey strings).
pub fn pmaps_equal[K, V](a &PMap[K, V], b &PMap[K, V]) bool {
	if a.len() != b.len() {
		return false
	}
	if a.len() == 0 {
		return true
	}
	for p, v in a.vals {
		w := b.vals[p] or { return false }
		if v != w {
			return false
		}
	}
	return true
}

pub fn maps_equal[K, V](a map[K]V, b map[K]V) bool {
	if a.len != b.len {
		return false
	}
	for k, v in a {
		if k !in b || b[k] != v {
			return false
		}
	}
	return true
}

// sb_at / sb_slice index and slice a string-or-bytes type parameter value
// (see transpiler tpFieldOperand). hi < 0 means len.
pub fn sb_at[T](x T, i int) u8 {
	return x[i]
}

pub fn sb_slice[T](x T, lo int, hi int) T {
	if hi < 0 {
		return x[lo..]
	}
	return x[lo..hi]
}

// V 0.5.3 dispatches interface methods only to types some reachable code
// casts to the interface: keep go2v's dynamic Stringer checks working.
fn go2v_keep_shim_casts() {
	_ = Stringer(Go2vPtrBoxBuilder{})
	_ = Stringer(go_syscall.Errno(0))
	_ = Stringer(go_syscall.Signal(0))
}

const go2v_keep_shim_casts_ref = voidptr(go2v_keep_shim_casts)

// any_key_eq is Go's == on two any values used as keys (context.Value).
// V's own == on an interface emits broken C (V 0.5.3) once a map or a
// generic struct instance was boxed into it, so this never uses it: each
// translated package registers == for its comparable types (reg_any_eq,
// keyed by the raw dynamic type tag), builtins compare typed here, and
// anything else (pointers, uncomparable values) by identity.
pub fn any_key_eq(a Any, b Any) bool {
	ty := iface_typ(a)
	if ty != iface_typ(b) {
		return false
	}
	if ikey(a) == ikey(b) {
		return true
	}
	if is_ptrbox_typ(ty) {
		return iface_id(a) == iface_id(b)
	}
	f := find_any_eq(ty) or { return false }
	return f(a, b)
}

__global aeq_typ [4096]u32
__global aeq_fn [4096]fn (Any, Any) bool

// reg_any_eq registers Go == for values of dynamic type tag t (a plain C
// table: consts, which register, run before V __global initializers).
pub fn reg_any_eq(t u32, f fn (Any, Any) bool) bool {
	mut i := int(t & 4095)
	for _ in 0 .. 4096 {
		if aeq_typ[i] == 0 || aeq_typ[i] == t {
			aeq_typ[i] = t
			aeq_fn[i] = f
			return true
		}
		i = (i + 1) & 4095
	}
	return false
}

fn find_any_eq(t u32) ?fn (Any, Any) bool {
	mut i := int(t & 4095)
	for {
		v := aeq_typ[i]
		if v == t {
			return aeq_fn[i]
		}
		if v == 0 {
			return none
		}
		i = (i + 1) & 4095
	}
	return none
}

const go2v_aeq_builtins = reg_builtin_eqs()

fn reg_builtin_eqs() bool {
	reg_any_eq(iface_typ(Any('')), fn (a Any, b Any) bool {
		return unsafe { (&Cell[string](ikey(a))).v } == unsafe { (&Cell[string](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(0)), fn (a Any, b Any) bool {
		return unsafe { (&Cell[int](ikey(a))).v } == unsafe { (&Cell[int](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(i64(0))), fn (a Any, b Any) bool {
		return unsafe { (&Cell[i64](ikey(a))).v } == unsafe { (&Cell[i64](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(u64(0))), fn (a Any, b Any) bool {
		return unsafe { (&Cell[u64](ikey(a))).v } == unsafe { (&Cell[u64](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(i32(0))), fn (a Any, b Any) bool {
		return unsafe { (&Cell[i32](ikey(a))).v } == unsafe { (&Cell[i32](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(u8(0))), fn (a Any, b Any) bool {
		return unsafe { (&Cell[u8](ikey(a))).v } == unsafe { (&Cell[u8](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(false)), fn (a Any, b Any) bool {
		return unsafe { (&Cell[bool](ikey(a))).v } == unsafe { (&Cell[bool](ikey(b))).v }
	})
	reg_any_eq(iface_typ(Any(f64(0))), fn (a Any, b Any) bool {
		return unsafe { (&Cell[f64](ikey(a))).v } == unsafe { (&Cell[f64](ikey(b))).v }
	})
	return true
}

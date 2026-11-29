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

// Shim for weak: a strong pointer (V's GC offers no weak references), so
// Value never reports a collected object.
module go_weak

pub struct Pointer[T] {
pub:
	p &T = unsafe { nil }
}

pub fn make[T](p &T) Pointer[T] {
	return unsafe { Pointer[T]{p: p} }
}

pub fn (w Pointer[T]) value() &T {
	return w.p
}

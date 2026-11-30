// Shim for weak: a strong pointer (V's GC offers no weak references), so
// Value never reports a collected object. Pointer is not generic: V
// mis-instantiates generic structs converted to interfaces inside generic
// code (fips140cache keys a sync.Map by weak.Pointer[K]).
module go_weak

pub struct Pointer {
pub:
	p voidptr
}

pub fn make[T](p &T) Pointer {
	return Pointer{
		p: voidptr(p)
	}
}

pub fn (w Pointer) value() voidptr {
	return w.p
}

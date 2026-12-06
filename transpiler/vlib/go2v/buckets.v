module go2v

// Code generated for go2v: bucketed copies of hot generic helpers.
// V's markused walker is cubic in the instantiation count of one generic
// fn; the transpiler spreads call sites over these copies by type hash.

pub fn unbox2_b0[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b1[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b2[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b3[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b4[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b5[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b6[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b7[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b8[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b9[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b10[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b11[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b12[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b13[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b14[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unbox2_b15[I, T](x I) T {
	return unsafe { *(&T(ikey(x))) }
}

pub fn unref2_b0[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b1[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b2[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b3[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b4[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b5[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b6[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b7[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b8[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b9[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b10[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b11[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b12[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b13[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b14[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unref2_b15[I, T](x I) &T {
	// through a struct: V's &T(p) is a value cast when T aliases a slice
	// or string
	p := ikey(x)
	return unsafe { &(&Cell[T](p)).v }
}

pub fn unbox_str_b0[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b1[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b2[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b3[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b4[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b5[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b6[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b7[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b8[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b9[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b10[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b11[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b12[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b13[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b14[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn unbox_str_b15[I, T](x I) T {
	s := unbox2[I, string](x)
	return T(s)
}

pub fn zero_b0[T]() T {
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

pub fn zero_b1[T]() T {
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

pub fn zero_b2[T]() T {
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

pub fn zero_b3[T]() T {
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

pub fn zero_b4[T]() T {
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

pub fn zero_b5[T]() T {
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

pub fn zero_b6[T]() T {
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

pub fn zero_b7[T]() T {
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

pub fn zero_b8[T]() T {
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

pub fn zero_b9[T]() T {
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

pub fn zero_b10[T]() T {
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

pub fn zero_b11[T]() T {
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

pub fn zero_b12[T]() T {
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

pub fn zero_b13[T]() T {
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

pub fn zero_b14[T]() T {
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

pub fn zero_b15[T]() T {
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

pub fn cp_b0[T](x T) T {
	return x
}

pub fn cp_b1[T](x T) T {
	return x
}

pub fn cp_b2[T](x T) T {
	return x
}

pub fn cp_b3[T](x T) T {
	return x
}

pub fn cp_b4[T](x T) T {
	return x
}

pub fn cp_b5[T](x T) T {
	return x
}

pub fn cp_b6[T](x T) T {
	return x
}

pub fn cp_b7[T](x T) T {
	return x
}

pub fn cp_b8[T](x T) T {
	return x
}

pub fn cp_b9[T](x T) T {
	return x
}

pub fn cp_b10[T](x T) T {
	return x
}

pub fn cp_b11[T](x T) T {
	return x
}

pub fn cp_b12[T](x T) T {
	return x
}

pub fn cp_b13[T](x T) T {
	return x
}

pub fn cp_b14[T](x T) T {
	return x
}

pub fn cp_b15[T](x T) T {
	return x
}

pub fn new_val_b0[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b1[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b2[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b3[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b4[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b5[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b6[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b7[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b8[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b9[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b10[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b11[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b12[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b13[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b14[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

pub fn new_val_b15[T](v T) &T {
	unsafe {
		p := &T(voidptr(malloc(sizeof(T))))
		*p = v
		return p
	}
}

// Shim for Go's sync/atomic. Values are guarded by a spin-free mutex so the
// types stay correct under V's `spawn`.
module go_sync_atomic

import sync

pub struct Pointer[T] {
mut:
	m sync.Mutex
	p &T = unsafe { nil }
}

pub fn (mut a Pointer[T]) load() &T {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.p
}

pub fn (mut a Pointer[T]) store(v &T) {
	a.m.lock()
	a.p = v
	a.m.unlock()
}

pub fn (mut a Pointer[T]) swap(v &T) &T {
	a.m.lock()
	old := a.p
	a.p = v
	a.m.unlock()
	return old
}

pub fn (mut a Pointer[T]) compare_and_swap(old &T, new &T) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.p == old {
		a.p = new
		return true
	}
	return false
}

pub struct Int32 {
mut:
	m sync.Mutex
	v i32
}

pub fn (mut a Int32) load() i32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

pub fn (mut a Int32) store(v i32) {
	a.m.lock()
	a.v = v
	a.m.unlock()
}

pub fn (mut a Int32) add(d i32) i32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	a.v += d
	return a.v
}

pub struct Int64 {
mut:
	m sync.Mutex
	v i64
}

pub fn (mut a Int64) load() i64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

pub fn (mut a Int64) store(v i64) {
	a.m.lock()
	a.v = v
	a.m.unlock()
}

pub fn (mut a Int64) add(d i64) i64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	a.v += d
	return a.v
}

pub struct Bool {
mut:
	m sync.Mutex
	v bool
}

pub fn (mut a Bool) load() bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

pub fn (mut a Bool) store(v bool) {
	a.m.lock()
	a.v = v
	a.m.unlock()
}

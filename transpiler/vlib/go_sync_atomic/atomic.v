// Shim for Go's sync/atomic. Values are guarded by a spin-free mutex so the
// types stay correct under V's `spawn`.
module go_sync_atomic

import sync
import go2v

pub struct Pointer[T] {
mut:
	m sync.Mutex
	p &T = unsafe { nil }
}

// str: V's auto str for `&T` with an array T derefs a string (bad C)
pub fn (p &Pointer[T]) str() string {
	return '{{} ' + if isnil(p.p) { 'nil' } else { '0x' + u64(unsafe { voidptr(p.p) }).hex() } + '}'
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
	a.p = unsafe { v }
	a.m.unlock()
}

pub fn (mut a Pointer[T]) swap(v &T) &T {
	a.m.lock()
	old := a.p
	a.p = unsafe { v }
	a.m.unlock()
	return old
}

pub fn (mut a Pointer[T]) compare_and_swap(old &T, new &T) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if unsafe { voidptr(a.p) == voidptr(old) } { // identity (V would compare pointees)
		a.p = unsafe { new }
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

pub fn (mut a Bool) swap(v bool) bool {
	a.m.lock()
	old := a.v
	a.v = v
	a.m.unlock()
	return old
}

pub fn (mut a Bool) compare_and_swap(old bool, new bool) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.v == old {
		a.v = new
		return true
	}
	return false
}

// Function forms on plain integers. V has no 32/64-bit atomics on
// arbitrary addresses here; a global mutex keeps them consistent.
__global atomic_mu = sync.new_mutex()

pub fn load_int32(addr &i32) i32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	return unsafe { *addr }
}

pub fn store_int32(addr &i32, v i32) {
	atomic_mu.lock()
	unsafe {
		*addr = v
	}
	atomic_mu.unlock()
}

pub fn add_int32(addr &i32, delta i32) i32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		*addr += delta
		return *addr
	}
}

pub fn load_int64(addr &i64) i64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	return unsafe { *addr }
}

pub fn store_int64(addr &i64, v i64) {
	atomic_mu.lock()
	unsafe {
		*addr = v
	}
	atomic_mu.unlock()
}

pub fn add_int64(addr &i64, delta i64) i64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		*addr += delta
		return *addr
	}
}

pub struct Uint32 {
mut:
	m sync.Mutex
	v u32
}

pub fn (mut a Uint32) load() u32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

pub fn (mut a Uint32) store(v u32) {
	a.m.lock()
	a.v = v
	a.m.unlock()
}

pub fn (mut a Uint32) add(d u32) u32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	a.v += d
	return a.v
}

pub fn (mut a Uint32) compare_and_swap(old u32, new u32) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.v == old {
		a.v = new
		return true
	}
	return false
}

pub struct Uint64 {
mut:
	m sync.Mutex
	v u64
}

pub fn (mut a Uint64) load() u64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

pub fn (mut a Uint64) store(v u64) {
	a.m.lock()
	a.v = v
	a.m.unlock()
}

pub fn (mut a Uint64) add(d u64) u64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	a.v += d
	return a.v
}

pub fn (mut a Uint64) compare_and_swap(old u64, new u64) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.v == old {
		a.v = new
		return true
	}
	return false
}


pub fn load_uint32(addr &u32) u32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	return unsafe { *addr }
}

pub fn store_uint32(addr &u32, v u32) {
	atomic_mu.lock()
	unsafe {
		*addr = v
	}
	atomic_mu.unlock()
}

pub fn add_uint32(addr &u32, delta u32) u32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		*addr += delta
		return *addr
	}
}

pub fn compare_and_swap_uint32(addr &u32, old u32, new u32) bool {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		if *addr == old {
			*addr = new
			return true
		}
	}
	return false
}

pub fn load_uint64(addr &u64) u64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	return unsafe { *addr }
}

pub fn store_uint64(addr &u64, v u64) {
	atomic_mu.lock()
	unsafe {
		*addr = v
	}
	atomic_mu.unlock()
}

pub fn add_uint64(addr &u64, delta u64) u64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		*addr += delta
		return *addr
	}
}

pub fn compare_and_swap_uint64(addr &u64, old u64, new u64) bool {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		if *addr == old {
			*addr = new
			return true
		}
	}
	return false
}

pub fn (mut a Int32) swap(v i32) i32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	old := a.v
	a.v = v
	return old
}

pub fn (mut a Int32) compare_and_swap(old i32, new i32) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.v == old {
		a.v = new
		return true
	}
	return false
}

pub fn (mut a Int64) swap(v i64) i64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	old := a.v
	a.v = v
	return old
}

pub fn (mut a Int64) compare_and_swap(old i64, new i64) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if a.v == old {
		a.v = new
		return true
	}
	return false
}

pub fn (mut a Uint32) swap(v u32) u32 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	old := a.v
	a.v = v
	return old
}

pub fn (mut a Uint64) swap(v u64) u64 {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	old := a.v
	a.v = v
	return old
}

// Value is atomic.Value: it stores and loads one interface value. Go's
// panics (Store(nil), changing the concrete type after the first Store)
// are not replicated; loading before any Store returns the nil sentinel.
pub struct Value {
mut:
	m sync.Mutex
	v go2v.Any
}

pub fn (mut a Value) load() go2v.Any {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	return a.v
}

fn any_same(a go2v.Any, b go2v.Any) bool {
	an := isnil(voidptr(unsafe { *(&voidptr(&a)) })) || a is go2v.Nil
	bn := isnil(voidptr(unsafe { *(&voidptr(&b)) })) || b is go2v.Nil
	if an || bn {
		return an && bn
	}
	return go2v.any_tix(a) == go2v.any_tix(b) && go2v.ikey(a) == go2v.ikey(b)
}

pub fn (mut a Value) swap(x go2v.Any) go2v.Any {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	old := a.v
	a.v = x
	return old
}

pub fn (mut a Value) compare_and_swap(old go2v.Any, new go2v.Any) bool {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	if !any_same(a.v, old) {
		return false
	}
	a.v = new
	return true
}

pub fn (mut a Value) store(x go2v.Any) {
	a.m.lock()
	defer {
		a.m.unlock()
	}
	a.v = x
}

pub fn swap_int32(addr &i32, new i32) i32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		old := *addr
		*addr = new
		return old
	}
}

pub fn compare_and_swap_int32(addr &i32, old i32, new i32) bool {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		if *addr == old {
			*addr = new
			return true
		}
	}
	return false
}

pub fn swap_int64(addr &i64, new i64) i64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		old := *addr
		*addr = new
		return old
	}
}

pub fn compare_and_swap_int64(addr &i64, old i64, new i64) bool {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		if *addr == old {
			*addr = new
			return true
		}
	}
	return false
}

pub fn load_uintptr(addr &usize) usize {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	return unsafe { *addr }
}

pub fn store_uintptr(addr &usize, v usize) {
	atomic_mu.lock()
	unsafe {
		*addr = v
	}
	atomic_mu.unlock()
}

pub fn add_uintptr(addr &usize, delta usize) usize {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		*addr += delta
	}
	return unsafe { *addr }
}

pub fn swap_uintptr(addr &usize, v usize) usize {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	old := unsafe { *addr }
	unsafe {
		*addr = v
	}
	return old
}

pub fn compare_and_swap_uintptr(addr &usize, old usize, new usize) bool {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	if unsafe { *addr } == old {
		unsafe {
			*addr = new
		}
		return true
	}
	return false
}

pub fn swap_uint32(addr &u32, new u32) u32 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		old := *addr
		*addr = new
		return old
	}
}

pub fn swap_uint64(addr &u64, new u64) u64 {
	atomic_mu.lock()
	defer {
		atomic_mu.unlock()
	}
	unsafe {
		old := *addr
		*addr = new
		return old
	}
}

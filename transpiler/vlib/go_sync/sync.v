// Shim for Go's sync package. Method names follow go2v naming rules
// (Lock -> lock_, RLock -> r_lock).
module go_sync

import sync
import go2v

pub struct Mutex {
mut:
	m sync.Mutex
}

pub fn (mut m Mutex) lock_() {
	m.m.lock()
}

pub fn (mut m Mutex) unlock() {
	m.m.unlock()
}

pub fn (mut m Mutex) try_lock() bool {
	return m.m.try_lock()
}

pub struct RWMutex {
mut:
	m sync.RwMutex
}

pub fn (mut m RWMutex) lock_() {
	m.m.lock()
}

pub fn (mut m RWMutex) unlock() {
	m.m.unlock()
}

pub fn (mut m RWMutex) r_lock() {
	m.m.rlock()
}

pub fn (mut m RWMutex) r_unlock() {
	m.m.runlock()
}

pub struct Once {
mut:
	done bool
	m    sync.Mutex
}

pub fn (mut o Once) do(f fn ()) {
	if o.done {
		return
	}
	o.m.lock()
	if !o.done {
		o.done = true
		f()
	}
	o.m.unlock()
}

// WaitGroup mirrors sync.WaitGroup. The counter lives behind an inner pointer
// that is created on first use, so the zero value works like Go's and struct
// copies made when the WaitGroup crosses a `spawn` boundary keep sharing the
// same counter (V closure captures and value params copy the outer struct).
pub struct WaitGroup {
mut:
	wg &sync.WaitGroup = unsafe { nil }
}

pub fn (mut w WaitGroup) add(n int) {
	if isnil(w.wg) {
		w.wg = sync.new_waitgroup()
	}
	w.wg.add(n)
}

pub fn (mut w WaitGroup) done() {
	if !isnil(w.wg) {
		w.wg.done()
	}
}

pub fn (mut w WaitGroup) wait() {
	if !isnil(w.wg) {
		w.wg.wait()
	}
}

// Pool is a simple free list (not per-thread). New is not supported.
pub struct Pool {
mut:
	items []go2v.Any
	mu    sync.Mutex
}

pub fn (mut p Pool) get() go2v.Any {
	p.mu.lock()
	defer {
		p.mu.unlock()
	}
	if p.items.len == 0 {
		return go2v.Any(go2v.Nil{})
	}
	return p.items.pop()
}

pub fn (mut p Pool) put(x go2v.Any) {
	p.mu.lock()
	p.items << x
	p.mu.unlock()
}

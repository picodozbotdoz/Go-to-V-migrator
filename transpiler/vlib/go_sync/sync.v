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

pub fn (mut m RWMutex) try_lock() bool {
	return m.m.try_wlock()
}

pub fn (mut m RWMutex) try_r_lock() bool {
	return m.m.try_rlock()
}

// RLocker: a Locker whose lock_/unlock take the read lock.
pub struct RLockerT {
mut:
	rw &RWMutex
}

pub fn (mut l RLockerT) lock_() {
	l.rw.r_lock()
}

pub fn (mut l RLockerT) unlock() {
	l.rw.r_unlock()
}

pub fn (mut m RWMutex) r_locker() Locker {
	return &RLockerT{rw: unsafe { &m }}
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

// once_func is sync.OnceFunc: it returns a function that runs f the first
// time it is called and makes later calls no-ops. The Once lives behind a
// pointer captured by the returned closure, so concurrent callers share it.
// (Go re-panics the original panic on later calls after f panicked; V
// propagates panics naturally but the re-panic shape is not replicated.)
pub fn once_func(f fn ()) fn () {
	mut o := &Once{}
	return fn [mut o, f]() {
		o.do(f)
	}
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

// go_ is WaitGroup.Go (Go 1.25).
pub fn (mut w WaitGroup) go_(f fn ()) {
	w.add(1)
	mut wg := w.wg
	go2v.go_spawn(fn [f, mut wg] () {
		f()
		wg.done()
	})
}

pub fn (mut w WaitGroup) wait() {
	if !isnil(w.wg) {
		w.wg.wait()
	}
}

// Pool mirrors sync.Pool's observable ordering: Put fills the private slot
// when empty and pushes to shared otherwise; Get drains the private slot
// first, then pops shared (LIFO), and returns the nil interface sentinel
// when empty (or New's result when New is set). Everything is guarded by
// a mutex; Go's per-P caches and victim GC have no observable effect on
// deterministic programs. Put(nil) is ignored, as in Go.
pub struct Pool {
mut:
	has_private bool
	private     go2v.Any
	items       []go2v.Any
	mu          sync.Mutex
pub mut:
	new fn () go2v.Any = unsafe { nil }
}

pub fn (mut p Pool) get() go2v.Any {
	p.mu.lock()
	defer {
		p.mu.unlock()
	}
	if p.has_private {
		p.has_private = false
		return p.private
	}
	if p.items.len > 0 {
		return p.items.pop()
	}
	if p.new != unsafe { nil } {
		return p.new()
	}
	return go2v.Any(go2v.Nil{})
}

pub fn (mut p Pool) put(x go2v.Any) {
	if x is go2v.Nil {
		return
	}
	p.mu.lock()
	defer {
		p.mu.unlock()
	}
	if !p.has_private {
		p.has_private = true
		p.private = x
		return
	}
	p.items << x
}

// once_value is sync.OnceValue: it returns a function that computes f's
// value the first time it is called and returns the cached value after
// that. State lives in a heap box and a Once behind pointer captures, so
// concurrent first callers block until f completes and then all see the
// same value. Two V 0.5.2 quirks shape this code: closures inside a
// generic function must re-declare the generic parameters
// (`fn [caps][A]()`), and nesting a second generic closure inside
// Once.do mis-specializes the C output when the outer function is
// instantiated with more than one type argument - so the once logic is
// inlined here instead of delegating to Once.do.
struct ValueBox[A] {
mut:
	v A
}

pub fn once_value[A](f fn () A) fn () A {
	mut o := &Once{}
	mut box := &ValueBox[A]{}
	return fn [mut o, mut box, f][A]() A {
		o.m.lock()
		if !o.done {
			o.done = true
			box.v = f()
		}
		o.m.unlock()
		return box.v
	}
}

struct ValuesBox[A, B] {
mut:
	a A
	b B
}

// once_values is sync.OnceValues.
pub fn once_values[A, B](f fn () (A, B)) fn () (A, B) {
	mut o := &Once{}
	mut box := &ValuesBox[A, B]{}
	return fn [mut o, mut box, f][A, B]() (A, B) {
		o.m.lock()
		if !o.done {
			o.done = true
			box.a, box.b = f()
		}
		o.m.unlock()
		return box.a, box.b
	}
}

// Map mirrors sync.Map. Value keys (string/int/i64/bool/f64) are tagged by
// dynamic type so equal values share one entry; any other key type falls
// back to pointer identity. Every method is mutex-guarded; Range snapshots
// the entries and invokes f outside the lock so callbacks may call back
// into the map, and its iteration order is unspecified, as in Go.
pub struct Map_ {
mut:
	mu   sync.Mutex
	m    map[string]go2v.Any
	keys map[string]go2v.Any
}

fn map_key(k go2v.Any) string {
	if k is string {
		return 's' + (k as string)
	}
	if k is int {
		return 'i' + (k as int).str()
	}
	if k is i64 {
		return 'I' + (k as i64).str()
	}
	if k is bool {
		return 'b' + (k as bool).str()
	}
	if k is f64 {
		return 'f' + (k as f64).str()
	}
	return 'p' + u64(go2v.ikey(k)).str()
}

fn (mut m Map_) ensure() {
	if isnil(m.m) {
		m.m = map[string]go2v.Any{}
	}
	if isnil(m.keys) {
		m.keys = map[string]go2v.Any{}
	}
}

pub fn (mut m Map_) load(k go2v.Any) (go2v.Any, bool) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	if v := m.m[map_key(k)] {
		return v, true
	}
	return go2v.Any(go2v.Nil{}), false
}

pub fn (mut m Map_) store(k go2v.Any, v go2v.Any) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	m.m[sk] = v
	m.keys[sk] = k
}

// clear is Map.Clear.
pub fn (mut m Map_) clear() {
	m.mu.lock()
	m.keys = map[string]go2v.Any{}
	m.m = map[string]go2v.Any{}
	m.mu.unlock()
}

pub fn (mut m Map_) delete(k go2v.Any) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	m.m.delete(sk)
	m.keys.delete(sk)
}

pub fn (mut m Map_) load_or_store(k go2v.Any, v go2v.Any) (go2v.Any, bool) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	if existing := m.m[sk] {
		return existing, true
	}
	m.m[sk] = v
	m.keys[sk] = k
	return v, false
}

// swap is Map.Swap: stores v and returns the previous value, if any.
pub fn (mut m Map_) swap(k go2v.Any, v go2v.Any) (go2v.Any, bool) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	prev := m.m[sk] or { go2v.Any(go2v.Nil{}) }
	loaded := sk in m.m
	m.m[sk] = v
	m.keys[sk] = k
	return prev, loaded
}

pub fn (mut m Map_) load_and_delete(k go2v.Any) (go2v.Any, bool) {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	if existing := m.m[sk] {
		m.m.delete(sk)
		m.keys.delete(sk)
		return existing, true
	}
	return go2v.Any(go2v.Nil{}), false
}

pub fn (mut m Map_) range(f fn (go2v.Any, go2v.Any) bool) {
	m.mu.lock()
	m.ensure()
	mut sks := []string{}
	mut vals := []go2v.Any{}
	mut ks := []go2v.Any{}
	for sk, v in m.m {
		sks << sk
		vals << v
		kv := m.keys[sk] or { go2v.Any(go2v.Nil{}) }
		ks << kv
	}
	m.mu.unlock()
	for i, sk in sks {
		_ = sk
		if !f(ks[i], vals[i]) {
			break
		}
	}
}

// Cond mirrors sync.Cond on top of V's channel-based sync.Cond: wait()
// releases the associated mutex and parks, signal() wakes one waiter,
// broadcast() wakes all. Like Go, Signal with no waiter is a no-op, so
// waiters must re-check their condition in a loop after waking.
// Locker is the sync.Locker interface NewCond takes.
pub interface Locker {
mut:
	lock_()
	unlock()
}

pub struct Cond {
mut:
	c sync.Cond
pub mut:
	l Locker = Locker(&Mutex{})
}

pub fn new_cond(l Locker) &Cond {
	// Only a *Mutex Locker is supported: unref2 reinterprets the interface
	// box, so a structurally valid non-Mutex Locker would silently corrupt
	// memory. Fail loudly instead.
	if l !is Mutex {
		panic('sync: NewCond: non-Mutex Locker not supported')
	}
	mp := go2v.unref2[Locker, Mutex](l)
	return &Cond{
		c: sync.new_cond(&mp.m)
		l: l
	}
}

pub fn (mut c Cond) wait() {
	c.c.wait()
}

pub fn (mut c Cond) signal() {
	c.c.signal()
}

pub fn (mut c Cond) broadcast() {
	c.c.broadcast()
}

// compare_and_swap is Map.CompareAndSwap (values compared like keys).
pub fn (mut m Map_) compare_and_swap(k go2v.Any, old go2v.Any, new go2v.Any) bool {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	if v := m.m[sk] {
		if map_key(v) == map_key(old) {
			m.m[sk] = new
			return true
		}
	}
	return false
}

// compare_and_delete is Map.CompareAndDelete.
pub fn (mut m Map_) compare_and_delete(k go2v.Any, old go2v.Any) bool {
	m.mu.lock()
	defer {
		m.mu.unlock()
	}
	m.ensure()
	sk := map_key(k)
	if v := m.m[sk] {
		if map_key(v) == map_key(old) {
			m.m.delete(sk)
			m.keys.delete(sk)
			return true
		}
	}
	return false
}

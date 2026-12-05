// Shim for Go's context package. Every context is a &Ctx node: background
// roots, cancelable nodes (WithCancel/WithTimeout/WithDeadline/
// WithCancelCause) that own a done channel closed exactly once, and value
// nodes that delegate everything but Value to their parent. Cancellation
// propagates parent -> children through registered child lists like Go's
// cancelCtx; contexts implemented outside the shim are watched by a thread.
module go_context

import sync
import go2v
import go_time

pub interface Context {
mut:
	deadline() (go_time.Time_, bool)
	done() chan go2v.Empty
	err_() !
	value(key go2v.Any) go2v.Any
}

pub type CancelFunc = fn ()

pub type CancelCauseFunc = fn (cause IError)

pub struct CanceledError {
	Error
}

pub fn (e CanceledError) msg() string {
	return 'context canceled'
}

pub struct DeadlineExceededError {
	Error
}

pub fn (e DeadlineExceededError) msg() string {
	return 'context deadline exceeded'
}

pub fn (e DeadlineExceededError) timeout() bool {
	return true
}

pub const canceled = IError(CanceledError{})
pub const deadline_exceeded = IError(DeadlineExceededError{})

enum Kind {
	background
	cancel
	value
	without_cancel
}

@[heap]
pub struct Ctx {
mut:
	kind         Kind
	name         string
	parent       ?Context
	mu           &sync.Mutex = sync.new_mutex()
	done_ch      chan go2v.Empty
	err_v        ?IError
	cause_v      ?IError
	children     []&Ctx
	has_deadline bool
	deadline_    go_time.Time_
	timer        ?&go_time.Timer
	key          go2v.Any = go2v.Any(go2v.Nil{})
	val          go2v.Any = go2v.Any(go2v.Nil{})
}

fn new_root(name string) &Ctx {
	return &Ctx{
		kind:    .background
		name:    name
		done_ch: chan go2v.Empty{}
	}
}

pub fn background() Context {
	return new_root('context.Background')
}

pub fn todo() Context {
	return new_root('context.TODO')
}

pub fn (mut c Ctx) deadline() (go_time.Time_, bool) {
	match c.kind {
		.background, .without_cancel {
			return go_time.Time_{}, false
		}
		.value {
			mut p := c.parent or { return go_time.Time_{}, false }
			return p.deadline()
		}
		.cancel {
			if c.has_deadline {
				return c.deadline_, true
			}
			mut p := c.parent or { return go_time.Time_{}, false }
			return p.deadline()
		}
	}
}

pub fn (mut c Ctx) done() chan go2v.Empty {
	if c.kind == .value {
		mut p := c.parent or { return c.done_ch }
		return p.done()
	}
	return c.done_ch
}

pub fn (mut c Ctx) err_() ! {
	if c.kind == .value {
		mut p := c.parent or { return }
		return p.err_()
	}
	c.mu.lock()
	e := c.err_v
	c.mu.unlock()
	if err := e {
		return err
	}
}

fn key_eq(a go2v.Any, b go2v.Any) bool {
	return go2v.any_tix(a) == go2v.any_tix(b) && a == b
}

pub fn (mut c Ctx) value(key go2v.Any) go2v.Any {
	if c.kind == .value && key_eq(c.key, key) {
		return c.val
	}
	if c.kind == .background {
		return go2v.Any(go2v.Nil{})
	}
	mut p := c.parent or { return go2v.Any(go2v.Nil{}) }
	return p.value(key)
}

pub fn (c &Ctx) str() string {
	return c.name
}

// cancel closes c's done channel (once) and cancels its children.
fn (mut c Ctx) cancel(err IError, cause IError) {
	c.mu.lock()
	if _ := c.err_v {
		c.mu.unlock()
		return
	}
	c.err_v = err
	c.cause_v = cause
	mut kids := c.children.clone()
	c.children = []
	c.done_ch.close()
	go2v.sel_notify()
	if mut t := c.timer {
		t.stop()
	}
	c.mu.unlock()
	for mut k in kids {
		k.cancel(err, cause)
	}
	// Go's removeChild: a canceled context leaves its parent's children, or a
	// long-lived parent keeps every finished request context (and all it
	// references) alive
	if par := c.parent {
		if mut pc := own_cancel(par) {
			pc.mu.lock()
			for i, k in pc.children {
				if voidptr(k) == voidptr(c) {
					pc.children.delete(i)
					break
				}
			}
			pc.mu.unlock()
		}
	}
}

// own_cancel finds the nearest cancelable shim ancestor of p.
fn own_cancel(p Context) ?&Ctx {
	if p is Ctx {
		mut c := unsafe { &Ctx(p) }
		match c.kind {
			.cancel {
				return c
			}
			.value {
				par := c.parent or { return none }
				return own_cancel(par)
			}
			else {
				return none
			}
		}
	}
	return none
}

fn is_shim_root(p Context) bool {
	if p is Ctx {
		c := unsafe { &Ctx(p) }
		match c.kind {
			.background, .without_cancel {
				return true
			}
			.value {
				par := c.parent or { return true }
				return is_shim_root(par)
			}
			else {
				return false
			}
		}
	}
	return false
}

fn new_cancel_ctx(parent Context) &Ctx {
	mut c := &Ctx{
		kind:    .cancel
		parent:  parent
		done_ch: chan go2v.Empty{}
	}
	if is_shim_root(parent) {
		return c
	}
	if mut pc := own_cancel(parent) {
		pc.mu.lock()
		if perr := pc.err_v {
			pcause := pc.cause_v or { perr }
			pc.mu.unlock()
			c.cancel(perr, pcause)
			return c
		}
		pc.children << c
		pc.mu.unlock()
		return c
	}
	// a foreign Context: watch it from a thread
	go2v.go_spawn(fn [mut c, parent] () {
		mut p := parent
		pd := p.done()
		cd := c.done_ch
		select {
			_ := <-pd {
				mut e := IError(canceled)
				p.err_() or { e = err }
				c.cancel(e, e)
			}
			_ := <-cd {}
		}
	})
	return c
}

pub fn with_cancel(parent Context) (Context, CancelFunc) {
	mut c := new_cancel_ctx(parent)
	c.name = 'context.WithCancel'
	return c, fn [mut c] () {
		c.cancel(canceled, canceled)
	}
}

pub fn with_cancel_cause(parent Context) (Context, CancelCauseFunc) {
	mut c := new_cancel_ctx(parent)
	c.name = 'context.WithCancelCause'
	return c, fn [mut c] (cause IError) {
		if cause is none {
			c.cancel(canceled, canceled)
		} else {
			c.cancel(canceled, cause)
		}
	}
}

pub fn with_deadline(parent Context, d go_time.Time_) (Context, CancelFunc) {
	return with_deadline_cause(parent, d, IError(none))
}

// with_deadline_cause is context.WithDeadlineCause: cause (when not nil)
// becomes context.Cause on expiry.
pub fn with_deadline_cause(parent Context, d go_time.Time_, cause IError) (Context, CancelFunc) {
	dl_cause := if cause is none { IError(deadline_exceeded) } else { cause }
	mut p := parent
	cur, ok := p.deadline()
	if ok {
		if cur.before(d) {
			// the parent's deadline is earlier: plain cancel semantics
			return with_cancel(parent)
		}
	}
	mut c := new_cancel_ctx(parent)
	c.name = 'context.WithDeadline'
	c.has_deadline = true
	c.deadline_ = d
	left := go_time.until(d)
	if left <= 0 {
		c.cancel(deadline_exceeded, dl_cause)
		return c, fn [mut c] () {
			c.cancel(canceled, canceled)
		}
	}
	c.mu.lock()
	if _ := c.err_v {
	} else {
		c.timer = go_time.after_func(left, fn [mut c, dl_cause] () {
			c.cancel(deadline_exceeded, dl_cause)
		})
	}
	c.mu.unlock()
	return c, fn [mut c] () {
		c.cancel(canceled, canceled)
	}
}

pub fn with_timeout(parent Context, timeout go_time.Duration_) (Context, CancelFunc) {
	return with_deadline(parent, go_time.now().add(timeout))
}

pub fn with_timeout_cause(parent Context, timeout go_time.Duration_, cause IError) (Context, CancelFunc) {
	return with_deadline_cause(parent, go_time.now().add(timeout), cause)
}

pub fn with_value(parent Context, key go2v.Any, val go2v.Any) Context {
	return &Ctx{
		kind:    .value
		name:    'context.WithValue'
		parent:  parent
		key:     key
		val:     val
		done_ch: chan go2v.Empty{}
	}
}

pub fn without_cancel(parent Context) Context {
	return &Ctx{
		kind:    .without_cancel
		name:    'context.WithoutCancel'
		parent:  parent
		done_ch: chan go2v.Empty{}
	}
}

// cause is context.Cause: the cause recorded by the nearest canceled
// ancestor, or the context's Err.
pub fn cause(c Context) ! {
	mut cc := c
	if oc := own_cancel(cc) {
		oc.mu.lock()
		cv := oc.cause_v
		oc.mu.unlock()
		if e := cv {
			return e
		}
	}
	cc.err_()!
}

// after_func is context.AfterFunc: f runs on its own thread once ctx is
// done. The returned stop reports whether it prevented f from running.
pub fn after_func(ctx Context, f fn ()) fn () bool {
	mut c := ctx
	mut st := &AfterState{}
	d := c.done()
	go2v.go_spawn(fn [d, f, mut st] () {
		_ := <-d
		st.mu.lock()
		if st.stopped {
			st.mu.unlock()
			return
		}
		st.ran = true
		st.mu.unlock()
		f()
	})
	return fn [mut st] () bool {
		st.mu.lock()
		defer {
			st.mu.unlock()
		}
		if st.ran || st.stopped {
			return false
		}
		st.stopped = true
		return true
	}
}

@[heap]
struct AfterState {
mut:
	mu      sync.Mutex
	ran     bool
	stopped bool
}

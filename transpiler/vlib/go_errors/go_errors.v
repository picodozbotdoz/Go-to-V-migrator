// Shim for Go's errors package.
//
// Translated call sites render as go_errors.<name> via the standard
// names.go mapping (errors.Is -> is_, errors.As -> as_, errors.Join ->
// join, errors.New -> new_), except errors.As which needs its generic
// parameter injected at the call site (see the errStdCall section in
// transpiler/stdlib.go).
//
// Unwrap interop: go2v translates `Unwrap() []error` methods to
// `fn (w &T) unwrap() []IError`, a plain slice return that any V value can
// expose structurally; Go2vUnwrapper matches exactly that shape. (The
// single-error `Unwrap() error` form translates to a bare `unwrap() !`
// result whose payload is not retrievable from V, so chains should use the
// slice form.)
module go_errors

import go2v

// Go2vUnwrapper matches go2v's translation of `Unwrap() []error`.
pub interface Go2vUnwrapper {
	unwrap() []IError
}

// Go2vErrIs matches go2v's translation of a custom `Is(error) bool` method
// (`fn (t &T) is_(err IError) bool`). errors.Is consults target.Is at every
// node of the searched tree, exactly like Go.
pub interface Go2vErrIs {
	is_(err IError) bool
}

// Go2vUnwrap1 matches single-child wrappers: go2v renders fmt.Errorf with
// exactly one %w verb as Go2vWrapErr1, whose Go counterpart implements
// Unwrap() error. Multi-%w wrappers and Unwrap() []error types do NOT
// implement it - Go's errors.Unwrap returns nil for those.
pub interface Go2vUnwrap1 {
	unwrap1() IError
}

// is_checker_of reports target's Is method, if it has one.
fn is_checker_of(target IError) ?Go2vErrIs {
	t := target
	if t is Go2vErrIs {
		return t
	}
	return none
}

// NewErr backs errors.New. The id field holds the allocation address, so two
// instances with equal messages stay unequal under V's field-wise interface
// comparison, matching Go's pointer identity for *errors.errorString.
pub struct NewErr {
pub mut:
	id   u64
	msg_ string
}

pub fn (e &NewErr) msg() string {
	return e.msg_
}

pub fn (e &NewErr) code() int {
	return 0
}

// JoinedErr backs errors.Join: msg() joins the parts with "\n" and Is/As
// walk the parts like Go's Unwrap() []error on the join error.
pub struct JoinedErr {
pub:
	parts []IError
}

pub fn (j &JoinedErr) msg() string {
	mut msgs := []string{}
	for p in j.parts {
		msgs << p.msg()
	}
	return msgs.join('\n')
}

pub fn (j &JoinedErr) code() int {
	return 0
}

// new mirrors errors.New: every call yields a distinct error value.
pub fn new(msg string) IError {
	mut e := &NewErr{msg_: msg}
	e.id = u64(voidptr(e))
	return e
}

// join mirrors errors.Join: nil parts are skipped, all-nil yields nil.
pub fn join(parts ...IError) IError {
	mut kept := []IError{}
	for p in parts {
		if p !is none {
			kept << p
		}
	}
	if kept.len == 0 {
		return IError(none)
	}
	return &JoinedErr{parts: kept}
}

// next_of lists the direct children of an error node: joined parts first,
// then a translated Unwrap() []error chain link.
fn next_of(e IError) []IError {
	c := e
	if c is JoinedErr {
		return c.parts
	}
	if c is Go2vUnwrapper {
		return c.unwrap()
	}
	return []
}

// is_ mirrors errors.Is: true when e equals target, or target.Is(node) holds
// for any node, or any error reachable through Unwrap chains / joined parts
// equals target. Go consults target.Is at every node (== first), including
// the top level and each joined part.
pub fn is_(e IError, target IError) bool {
	if e is none {
		return false
	}
	checker := is_checker_of(target)
	mut stack := [e]
	for stack.len > 0 {
		cur := stack[stack.len - 1]
		stack.delete(stack.len - 1)
		if go2v.ierr_eq(cur, target) {
			return true
		}
		if checker != none {
			c := checker
			if c.is_(cur) {
				return true
			}
		}
		// push children in reverse so the stack pops them in order,
		// matching Go's left-to-right walk of Unwrap() []error parts
		kids := next_of(cur)
		for i := kids.len - 1; i >= 0; i-- {
			stack << kids[i]
		}
	}
	return false
}

// as_ mirrors errors.As: finds the first error in e's tree whose dynamic
// type is T and returns it, or none. The call site assigns the result to
// the Go target variable only on success, preserving Go's semantics of
// leaving the target untouched on a miss.
pub fn as_[T](e IError) ?T {
	if e is none {
		return none
	}
	mut stack := [e]
	for stack.len > 0 {
		cur := stack[stack.len - 1]
		stack.delete(stack.len - 1)
		cc := cur
		// V 0.5.3 rejects `cc is T` / `return cc` for T = &S in a generic
		// fn; an IError holding &S reports S's type index
		$if T is $interface {
			if cc is T {
				return cc
			}
		} $else $if T is $pointer {
			if cc.type_idx() == typeof[T]().idx - (1 << 16) {
				return unsafe { T(go2v.ikey(cc)) }
			}
		} $else {
			if cc.type_idx() == typeof[T]().idx {
				return unsafe { *(&T(go2v.ikey(cc))) }
			}
		}
		// push children in reverse so the stack pops them in order,
		// matching Go's left-to-right walk of Unwrap() []error parts
		kids := next_of(cc)
		for i := kids.len - 1; i >= 0; i-- {
			stack << kids[i]
		}
	}
	return none
}

// tree lists e's error tree in errors.As walk order (pre-order).
pub fn tree(e IError) []IError {
	mut out := []IError{}
	if e is none {
		return out
	}
	mut stack := [e]
	for stack.len > 0 {
		cur := stack[stack.len - 1]
		stack.delete(stack.len - 1)
		out << cur
		kids := next_of(cur)
		for i := kids.len - 1; i >= 0; i-- {
			stack << kids[i]
		}
	}
	return out
}

// unwrap mirrors errors.Unwrap: the single wrapped error of e, or nil.
// Only single-unwrap nodes qualify (fmt.Errorf with exactly one %w);
// slice-form wrappers and joined errors yield nil, matching Go (which
// consults Unwrap() error only).
pub fn unwrap(e IError) IError {
	if e is none {
		return IError(none)
	}
	c := e
	if c is Go2vUnwrap1 {
		return c.unwrap1()
	}
	return IError(none)
}

// err_unsupported is errors.ErrUnsupported.
pub const err_unsupported = new('unsupported operation')
// as_dyn stands in for errors.As with an interface-typed target.
pub fn as_dyn(e IError, target go2v.Any) bool {
	return false
}

fn zero_of[T]() T {
	$if T is $pointer {
		return unsafe { nil }
	} $else {
		return T{}
	}
}

// as_type is errors.AsType (Go 1.26).
// as_type_box is as_type for a non-struct error type T, which travels in
// IError as its generated box B{v: T}.
pub fn as_type_box[B, T](e IError) (T, bool) {
	if r := as_[B](e) {
		return r.v, true
	}
	return zero_of[T](), false
}

pub fn as_type[T](e IError) (T, bool) {
	if r := as_[T](e) {
		return r, true
	}
	return zero_of[T](), false
}

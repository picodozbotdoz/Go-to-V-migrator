module go2v

import sync
import sync.stdatomic
import time

// Wake-ups for selects lowered to polling (emitPollSelect). A blocked select
// used to poll its arms every 1 ms, so an idle program with a few blocked
// selects kept a core busy. Now every channel send and close that go2v
// emits calls sel_notify, and a blocked select parks on a semaphore until
// the next notification. It still re-polls after a timeout: receives do not
// notify (a send arm waiting for buffer space) and channel operations in
// hand-written V code may not either.

// SelWait is the per-select parking state; the semaphore is made on the
// first park.
pub struct SelWait {
mut:
	sem &sync.Semaphore = unsafe { nil }
}

__global sel_epoch = u64(0)
__global sel_nwait = u64(0)
__global sel_mu = sync.new_mutex()
__global sel_waiters = []&sync.Semaphore{}

// sel_notify wakes every parked select: a channel may have become ready.
@[inline]
pub fn sel_notify() {
	stdatomic.add_u64(&sel_epoch, 1)
	if stdatomic.load_u64(&sel_nwait) == 0 {
		return
	}
	sel_mu.lock()
	for s in sel_waiters {
		s.post()
	}
	sel_waiters.clear()
	stdatomic.store_u64(&sel_nwait, 0)
	sel_mu.unlock()
}

// sel_epoch_now is read before a polling round; sel_park returns at once
// when a notification came after it.
@[inline]
pub fn sel_epoch_now() u64 {
	return stdatomic.load_u64(&sel_epoch)
}

// sel_park blocks a select with no ready arm until a channel notification
// (or the re-poll timeout: 1 ms with send arms, 20 ms otherwise) and
// returns the next round number.
pub fn sel_park(mut w SelWait, epoch u64, n int, has_send bool) int {
	if has_send {
		return sel_wait(n)
	}
	if isnil(w.sem) {
		w.sem = sync.new_semaphore()
	}
	sel_mu.lock()
	if stdatomic.load_u64(&sel_epoch) != epoch {
		sel_mu.unlock()
		return n + 1
	}
	sel_waiters << w.sem
	stdatomic.add_u64(&sel_nwait, 1)
	sel_mu.unlock()
	w.sem.timed_wait(20 * time.millisecond)
	sel_mu.lock()
	for i, s in sel_waiters {
		if voidptr(s) == voidptr(w.sem) {
			sel_waiters.delete(i)
			stdatomic.store_u64(&sel_nwait, u64(sel_waiters.len))
			break
		}
	}
	sel_mu.unlock()
	return n + 1
}

// chan_try_pop is ch.try_pop(mut dst) through voidptrs: V 0.5.3 derefs a
// `mut rv` whose type is the pointer element of the channel.
pub fn chan_try_pop(ch voidptr, dst voidptr) ChanState {
	mut c := unsafe { &sync.Channel(ch) }
	return c.try_pop(dst)
}

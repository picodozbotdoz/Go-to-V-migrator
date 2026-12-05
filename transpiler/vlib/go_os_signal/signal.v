// Shim for os/signal: Notify installs a C signal handler that does Go's
// non-blocking send of the signal on every registered channel. Signal
// values are boxed when Notify runs, so the handler never allocates.
module go_os_signal

import os
import go2v
import go_syscall
import go_context

const max_sig = 65

struct SigReg {
mut:
	chans [max_sig][]chan go2v.OsSignal
	vals  [max_sig]go2v.OsSignal
	ok    [max_sig]bool
}

__global sig_reg = &SigReg{}

// default_sigs are the signals Notify(c) with no list relays.
const default_sigs = [1, 2, 3, 10, 12, 13, 14, 15, 17, 28]

fn on_signal(s os.Signal) {
	n := int(s)
	if n <= 0 || n >= max_sig {
		return
	}
	v := sig_reg.vals[n]
	for c in sig_reg.chans[n] {
		select {
			c <- v {}
			else {}
		}
	}
}

pub fn notify(c chan go2v.OsSignal, sig ...go2v.OsSignal) {
	mut nums := []int{}
	for s in sig {
		nums << s.go2v_signal_num()
	}
	if nums.len == 0 {
		nums = default_sigs.clone()
	}
	for n in nums {
		if n <= 0 || n >= max_sig {
			continue
		}
		if c !in sig_reg.chans[n] {
			sig_reg.chans[n] << c
		}
		if !sig_reg.ok[n] {
			sig_reg.vals[n] = go2v.OsSignal(go_syscall.Signal(n))
			sig_reg.ok[n] = true
			os.signal_opt(unsafe { os.Signal(n) }, on_signal) or {}
		}
	}
}

pub fn stop(c chan go2v.OsSignal) {
	for n in 0 .. max_sig {
		sig_reg.chans[n] = sig_reg.chans[n].filter(it != c)
	}
}

pub fn ignore(sig ...go2v.OsSignal) {
	for s in sig {
		os.signal_ignore(unsafe { os.Signal(s.go2v_signal_num()) })
	}
}

pub fn reset(sig ...go2v.OsSignal) {
	for s in sig {
		n := s.go2v_signal_num()
		if n > 0 && n < max_sig {
			sig_reg.chans[n] = []
			sig_reg.ok[n] = false
		}
		os.signal_opt(unsafe { os.Signal(n) }, unsafe { os.SignalHandler(C.SIG_DFL) }) or {}
	}
}

// notify_context is signal.NotifyContext: the context is cancelled when one
// of the signals arrives or stop is called.
pub fn notify_context(parent go_context.Context, sig ...go2v.OsSignal) (go_context.Context, go_context.CancelFunc) {
	mut ctx, cancel := go_context.with_cancel(parent)
	c := chan go2v.OsSignal{cap: 1}
	notify(c, ...sig)
	done := ctx.done()
	go2v.go_spawn(fn [c, done, cancel] () {
		select {
			_ := <-c {
				cancel()
			}
			_ := <-done {}
		}
	})
	return ctx, fn [c, cancel] () {
		stop(c)
		cancel()
	}
}

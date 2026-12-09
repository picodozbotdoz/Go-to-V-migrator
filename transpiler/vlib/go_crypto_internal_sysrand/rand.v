// Shim for crypto/internal/sysrand: the OS random source via V's crypto.rand.
module go_crypto_internal_sysrand

import crypto.rand

pub fn read(b_ []u8) {
	mut b := unsafe { b_ }
	if b.len == 0 {
		return
	}
	rand.read(mut b) or { panic('crypto/rand: failed to read random data: ${err}') }
}

// Shim for crypto/internal/sysrand: the OS random source (getrandom(2)).
module go_crypto_internal_sysrand

import go2v

pub fn read(b []u8) {
	if b.len == 0 {
		return
	}
	go2v.os_random(b) or { panic('crypto/rand: failed to read random data: ${err}') }
}

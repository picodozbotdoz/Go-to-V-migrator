// Shim for Go's hash package: the Hash/Hash32/Hash64 interfaces. Methods
// sit under `mut:` matching the pointer-receiver implementations that
// translated packages (hash/fnv) emit; size/block_size are non-mutating
// and live outside the mut section.
module go_hash

import go_io

pub interface Hash {
	go_io.Writer // embedded so a Hash converts to io.Writer in V
	size() int
	block_size() int
mut:
	sum(b []u8) []u8
	reset()
}

// Cloner is hash.Cloner (Go 1.25).
pub interface Cloner {
	Hash
mut:
	clone() !Cloner
}

pub interface Hash32 {
Hash
mut:
	sum32() u32
}

pub interface Hash64 {
Hash
mut:
	sum64() u64
}

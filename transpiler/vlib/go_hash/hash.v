// Shim for Go's hash package: the Hash/Hash32/Hash64 interfaces. Methods
// sit under `mut:` matching the pointer-receiver implementations that
// translated packages (hash/fnv) emit; size/block_size are non-mutating
// and live outside the mut section.
module go_hash

pub interface Hash {
mut:
	write(p []u8) !int
	sum(b []u8) []u8
	reset()
	size() int
	block_size() int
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

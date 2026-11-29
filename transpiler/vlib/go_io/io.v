// Shim for Go's io package.
module go_io

pub const eof = error('EOF')

pub interface Writer {
mut:
	write(p []u8) !int
}

pub interface Reader {
mut:
	read(mut p []u8) !int
}

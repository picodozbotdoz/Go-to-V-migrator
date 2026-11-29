// Shim for Go's io package.
module go_io

pub const eof = error('EOF')

pub const err_short_write = error('short write')

pub const err_unexpected_eof = error('unexpected EOF')

pub interface Writer {
mut:
	write(p []u8) !int
}

pub interface WriteCloser {
Writer
mut:
	close() !
}

pub interface Reader {
mut:
	read(mut p []u8) !int
}

pub fn read_all(mut r Reader) ![]u8 {
	mut out := []u8{}
	mut buf := []u8{len: 4096}
	for {
		n := r.read(mut buf) or {
			if err.msg() == 'EOF' {
				return out
			}
			return err
		}
		if n == 0 {
			return out
		}
		out << buf[..n]
	}
	return out
}

pub interface ByteReader {
mut:
	read_byte() !u8
}

pub interface ByteScanner {
mut:
	read_byte() !u8
	unread_byte() !
}

pub interface RuneReader {
mut:
	read_rune() !(rune, int)
}

pub interface RuneScanner {
mut:
	read_rune() !(rune, int)
	unread_rune() !
}

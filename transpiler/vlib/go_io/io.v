// Shim for Go's io package.
module go_io

pub const eof = error('EOF')

pub const err_short_write = error('short write')

pub const err_unexpected_eof = error('unexpected EOF')

pub const err_no_progress = error('multiple Read calls return no data or error')

pub interface Writer {
mut:
	write(p []u8) !int
}

pub interface StringWriter {
mut:
	write_string(s string) !int
}

pub interface WriterTo {
mut:
	write_to(mut w Writer) !i64
}

pub interface ReaderFrom {
mut:
	read_from(mut r Reader) !i64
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

pub fn read_all(r_ Reader) ![]u8 {
	mut r := r_ // interface values share the reader they hold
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

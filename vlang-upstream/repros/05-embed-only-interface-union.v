interface Reader {
	read() int
}

interface Closer {
	close()
}

interface ReadCloser {
	Reader
	Closer
}

interface Stringish {
	str() string
}

struct File {}

fn (f File) read() int {
	return 1
}

fn (f File) close() {}

struct Unrelated {
	a int
}

fn (u Unrelated) str() string {
	return 'u'
}

fn use(rc ReadCloser) int {
	return rc.read()
}

fn main() {
	println(use(File{}))
	s := Stringish(Unrelated{})
	println(s.str())
	rc := ReadCloser(File{})
	_ = rc
}

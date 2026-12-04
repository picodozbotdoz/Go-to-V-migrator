module main
import bytesx
fn main() {
	n := 3
	b := bytesx.Bytes([]u8{len: n})
	println(b.len)
}

// Shim for io/ioutil: the deprecated wrappers over io and os.
module go_io_ioutil

import os
import go2v
import go_io

pub fn read_all(r go_io.Reader) ![]u8 {
	return go_io.read_all(r)!
}

pub fn read_file(filename string) ![]u8 {
	return go2v.os_read_file(filename)!
}

pub fn write_file(filename string, data []u8, perm u32) ! {
	go2v.write_file(filename, data, perm)!
}

pub fn temp_file(dir string, pattern string) !&go2v.File {
	return go2v.os_create_temp(dir, pattern)!
}

pub fn temp_dir(dir string, pattern string) !string {
	return go2v.mkdir_temp(dir, pattern)!
}

pub fn nop_closer(r go_io.Reader) go_io.ReadCloser {
	return go_io.nop_closer(r)
}

pub const discard = go_io.discard

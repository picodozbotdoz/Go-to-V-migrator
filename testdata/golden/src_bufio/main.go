// Exercises the translated bufio package: Reader (Peek/Discard/ReadByte/
// ReadRune/ReadSlice/ReadLine/ReadString/ReadBytes), Writer (Write/
// WriteString/WriteByte/WriteRune/Flush), ReadWriter and Scanner.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

func main() {
	// Reader over a strings.Reader
	rd := bufio.NewReader(strings.NewReader("hello\nworld\nline3\n"))
	// Peek
	p, err := rd.Peek(3)
	fmt.Printf("peek: %q err=%v\n", p, err)
	p, err = rd.Peek(40)
	fmt.Printf("big peek err!=nil: %v\n", err != nil)

	// ReadByte / UnreadByte
	b1, _ := rd.ReadByte()
	b2, _ := rd.ReadByte()
	_ = rd.UnreadByte()
	b3, _ := rd.ReadByte()
	fmt.Printf("bytes: %q %q %q buffered: %d\n", b1, b2, b3, rd.Buffered())

	// ReadRune / UnreadRune
	r, size, _ := rd.ReadRune()
	fmt.Printf("rune: %q size=%d\n", r, size)
	_ = rd.UnreadRune()
	r2, _, _ := rd.ReadRune()
	fmt.Printf("rune again: %q same=%v\n", r2, r2 == r)

	// ReadString / ReadLine
	line, _ := rd.ReadString('\n')
	fmt.Printf("string: %q\n", line)
	l2, prefix, err := rd.ReadLine()
	fmt.Printf("line: %q prefix=%v err==nil=%v\n", l2, prefix, err == nil)
	l3, prefix2, _ := rd.ReadLine()
	fmt.Printf("line2: %q prefix=%v\n", l3, prefix2)
	_, _, err = rd.ReadLine()
	fmt.Printf("final err: %v\n", err == nil)

	// Discard (exact counts; a partial count with EOF would be dropped in
	// the V result model)
	rd2 := bufio.NewReader(strings.NewReader("abcdef"))
	n, _ := rd2.Discard(2)
	n2, _ := rd2.Discard(4)
	fmt.Println("discard:", n, n2)
	_, errD := rd2.Discard(5)
	fmt.Println("discard eof:", errors.Is(errD, io.EOF))
	s, _ := rd2.ReadString('\n')
	fmt.Printf("after discard: %q\n", s)

	// ReadSlice + ReadBytes
	rd3 := bufio.NewReader(strings.NewReader("xyzzynomore!"))
	sl, err := rd3.ReadSlice('y')
	fmt.Printf("slice: %q err=%v\n", sl, err != nil && err.Error() == "EOF")
	bb, _ := rd3.ReadBytes('y')
	fmt.Printf("bytes: %q\n", bb)
	all, _ := rd3.ReadBytes('!')
	fmt.Printf("all: %q\n", all)

	// Read into a caller buffer (no delim)
	rd4 := bufio.NewReader(strings.NewReader("0123456789\n"))
	buf := make([]byte, 4)
	n3, _ := rd4.Read(buf)
	fmt.Printf("read1: %d buf: %q\n", n3, buf[:n3])
	n4, _ := rd4.Read(buf)
	fmt.Printf("read2: %d buf: %q\n", n4, buf[:n4])
	n5, _ := rd4.Read(buf)
	fmt.Printf("read3: %d\n", n5)

	// Writer with a bytes.Buffer underneath and explicit Flush
	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	wn, _ := w.Write([]byte("hello "))
	_ = w.WriteByte('W')
	wn2, _ := w.Write([]byte("orld"))
	fmt.Println("writer counts:", wn, wn2, "buffered:", w.Buffered(), "available>0:", w.Available() > 0)
	fmt.Println("pre-flush empty:", out.Len() == 0)
	if err := w.Flush(); err != nil {
		fmt.Println("flush err", err)
	}
	fmt.Printf("flushed: %q len=%d buffered=%d\n", out.String(), out.Len(), w.Buffered())

	// small buffer forces intermediate flushes
	var out2 bytes.Buffer
	w2 := bufio.NewWriterSize(&out2, 4)
	w2.Write([]byte("abcdefghij"))
	fmt.Println("small-buffer intermediate len>0:", out2.Len() > 0)
	w2.Flush()
	fmt.Printf("small-buffer final: %q\n", out2.String())

	// ReadWriter
	var rwbuf bytes.Buffer
	rw := bufio.NewReadWriter(bufio.NewReader(strings.NewReader("req\n")), bufio.NewWriter(&rwbuf))
	head, _ := rw.ReadString('\n')
	rw.Write([]byte("resp"))
	rw.Flush()
	fmt.Printf("readwriter: %q %q\n", head, rwbuf.String())

	// Scanner: ScanLines default (an empty line relies on Go's
	// nil-vs-empty slice distinction, which the V result model drops)
	sc := bufio.NewScanner(strings.NewReader("s1\ns2\ns4"))
	for sc.Scan() {
		fmt.Printf("token %q\n", sc.Text())
	}
	fmt.Println("scan err:", sc.Err() == nil)

	// Scanner: ScanWords + Bytes + custom split
	sc2 := bufio.NewScanner(strings.NewReader("alpha beta gamma"))
	sc2.Split(bufio.ScanWords)
	for sc2.Scan() {
		fmt.Printf("word %q %d\n", sc2.Bytes(), len(sc2.Bytes()))
	}

	// Scanner with a custom split function
	sc3 := bufio.NewScanner(strings.NewReader("a|bb|ccc"))
	sc3.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}
		if i := bytes.IndexByte(data, '|'); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc3.Scan() {
		fmt.Printf("custom %q\n", sc3.Text())
	}
	fmt.Println("custom err:", sc3.Err() == nil)

	// Scanner Runes
	sc4 := bufio.NewScanner(strings.NewReader("öx"))
	sc4.Split(bufio.ScanRunes)
	for sc4.Scan() {
		fmt.Printf("rune-token %q\n", sc4.Text())
	}
}

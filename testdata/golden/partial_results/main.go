// partial_results: values returned together with a non-nil error survive
// (V results carry one or the other, so go2v wraps the value in the error).
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

var errShort = errors.New("short")

func readSome(n int) (int, error) {
	if n > 3 {
		return 3, errShort
	}
	return n, nil
}

func wrap(n int) (int, error) {
	k, err := readSome(n)
	if err != nil {
		return k + 100, err
	}
	return k, nil
}

func prop(n int) (int, error) {
	k, err := readSome(n)
	if err != nil {
		return 0, err
	}
	return k, nil
}

func label(n int) (string, error) {
	if n < 0 {
		return "neg", fmt.Errorf("bad %d", n)
	}
	return "ok", nil
}

// eofReader returns its data and io.EOF from the same Read call.
type eofReader struct{ data string }

func (r *eofReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if r.data == "" {
		return n, io.EOF
	}
	return n, nil
}

// failReader yields some bytes, then a hard error with more bytes.
type failReader struct{ step int }

func (r *failReader) Read(p []byte) (int, error) {
	r.step++
	if r.step == 1 {
		return copy(p, "abc"), nil
	}
	return copy(p, "de"), errors.New("disk on fire")
}

// limitWriter accepts at most max bytes.
type limitWriter struct {
	max int
	got []byte
}

func (w *limitWriter) Write(p []byte) (int, error) {
	room := w.max - len(w.got)
	if len(p) > room {
		w.got = append(w.got, p[:room]...)
		return room, errors.New("full")
	}
	w.got = append(w.got, p...)
	return len(p), nil
}

func main() {
	n, err := readSome(5)
	fmt.Println(n, err, err == errShort, errors.Is(err, errShort))
	n, err = wrap(9)
	fmt.Println(n, err)
	n, err = prop(9)
	fmt.Println(n, err)
	s, err := label(-2)
	fmt.Println(s, err)
	if s, err := label(-1); err != nil {
		fmt.Println("folded:", s, err)
	}

	buf := make([]byte, 8)
	n, err = io.ReadFull(strings.NewReader("abc"), buf)
	fmt.Println(n, err, err == io.ErrUnexpectedEOF, string(buf[:n]))
	n, err = io.ReadFull(&eofReader{data: "hello"}, buf[:5])
	fmt.Println(n, err, string(buf[:n]))

	var r io.Reader = &eofReader{data: "xyz"}
	n, err = r.Read(buf)
	fmt.Println(n, err == io.EOF, string(buf[:n]))

	data, err := io.ReadAll(&failReader{})
	fmt.Printf("%q %v\n", data, err)

	w := &limitWriter{max: 4}
	c, err := io.Copy(w, strings.NewReader("abcdefgh"))
	fmt.Println(c, err, string(w.got))

	br := bufio.NewReader(strings.NewReader("one\ntwo"))
	for {
		line, err := br.ReadString('\n')
		fmt.Printf("%q %v\n", line, err)
		if err != nil {
			break
		}
	}

}

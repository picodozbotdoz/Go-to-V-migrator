package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type upper struct{ w io.Writer }

func (u upper) Write(p []byte) (int, error) {
	return u.w.Write([]byte(strings.ToUpper(string(p))))
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error { c.closed = true; return nil }

func main() {
	var sb strings.Builder
	n, err := io.Copy(&sb, strings.NewReader("copy me"))
	fmt.Println(n, err, sb.String())

	var b bytes.Buffer
	io.WriteString(&b, "abc")
	fmt.Println(b.String())

	lr := io.LimitReader(strings.NewReader("0123456789"), 4)
	all, _ := io.ReadAll(lr)
	fmt.Printf("%s\n", all)

	buf := make([]byte, 5)
	k, err := io.ReadFull(strings.NewReader("hello world"), buf)
	fmt.Println(k, err, string(buf))
	// (a short read's count is lost: V results carry a value or an error)
	_, err = io.ReadFull(strings.NewReader("hi"), buf)
	fmt.Println(err, errors.Is(err, io.ErrUnexpectedEOF))
	_, err = io.ReadFull(strings.NewReader(""), buf)
	fmt.Println(err == io.EOF)

	rc := io.NopCloser(strings.NewReader("nop"))
	data, _ := io.ReadAll(rc)
	fmt.Println(string(data), rc.Close())

	ct := &closeTracker{Reader: strings.NewReader("tracked")}
	var r io.ReadCloser = ct
	d2, _ := io.ReadAll(r)
	r.Close()
	fmt.Println(string(d2), ct.closed)

	var s1, s2 strings.Builder
	mw := io.MultiWriter(&s1, upper{&s2})
	fmt.Fprintf(mw, "multi %d", 7)
	fmt.Println(s1.String(), "|", s2.String())

	mr := io.MultiReader(strings.NewReader("ab"), strings.NewReader("cd"))
	d3, _ := io.ReadAll(mr)
	fmt.Println(string(d3))

	n2, err := io.CopyN(io.Discard, strings.NewReader("12345"), 3)
	fmt.Println(n2, err)
	_, err = io.CopyN(io.Discard, strings.NewReader("12"), 3)
	fmt.Println(err)
	io.Copy(os.Stdout, strings.NewReader("to stdout\n"))
}

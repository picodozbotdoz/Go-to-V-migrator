package main

import (
	"bytes"
	"fmt"
	"os"
	"sync"
)

type sink struct{ out *bytes.Buffer }

func (s *sink) Write(p []byte) (int, error) { s.out.Write(p); return len(p), nil }

var pool = &sync.Pool{New: func() any { return &bytes.Buffer{} }}

func main() {
	var b bytes.Buffer
	b.WriteString("hello ")
	var out bytes.Buffer
	s := &sink{out: &out}
	n, err := b.WriteTo(s)
	fmt.Println(n, err, b.Len(), out.String())
	b.WriteString("x")
	b.WriteTo(s)
	r := bytes.NewReader([]byte("héllo"))
	c, _ := r.ReadByte()
	r.UnreadByte()
	ch, sz, _ := r.ReadRune()
	ch2, sz2, _ := r.ReadRune()
	fmt.Println(c, ch, sz, ch2, sz2, r.Len(), r.Size())
	buf := pool.Get().(*bytes.Buffer)
	buf.WriteString("pooled")
	fmt.Println(buf.String())
	pool.Put(buf)
	var arr [4]byte
	arr[1] = 7
	fmt.Println(arr, fmt.Sprintf("%v", arr[:2]))
	fmt.Fprintln(os.Stdout, "done")
}

package main

import (
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
)

type opener interface {
	Open(path string) (fs.File, error)
}

type hostFs struct{}

func (hostFs) Open(p string) (fs.File, error) { return os.Open(p) }

func check(name string) error {
	if name == "" {
		return os.ErrInvalid
	}
	return nil
}

func main() {
	fmt.Println(html.UnescapeString("a &lt; b &amp;&amp; &quot;c&quot; &eacute;"), html.EscapeString("<x & 'y'>"))
	tf, _ := os.CreateTemp("", "fsfile")
	tf.WriteString("module t4\nrest")
	tf.Close()
	defer os.Remove(tf.Name())
	var o opener = hostFs{}
	f, err := o.Open(tf.Name())
	if err != nil {
		fmt.Println("err", err)
		return
	}
	defer f.Close()
	if info, e := f.Stat(); e == nil {
		fmt.Println(info.Size() > 0)
	}
	b := make([]byte, 9)
	n, _ := f.Read(b)
	fmt.Println(string(b[:n]))
	if s, ok := f.(io.Seeker); ok {
		s.Seek(0, io.SeekStart)
		n, _ = f.Read(b)
		fmt.Println("seek", string(b[:n]))
	}
	err = check("")
	fmt.Println(errors.Is(err, os.ErrInvalid), err)
}

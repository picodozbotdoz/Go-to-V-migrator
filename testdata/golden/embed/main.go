package main

import (
	"fmt"
	"strings"
)

type Logger struct {
	prefix string
	lines  []string
}

func (l *Logger) Log(msg string) {
	l.lines = append(l.lines, l.prefix+msg)
}

type Service struct {
	*Logger
	Name  string
	calls int
}

func (s *Service) Handle(req string) string {
	s.calls++
	s.Log("handled " + req)
	return strings.ToUpper(req)
}

type Reader interface {
	Read() string
}

type Writer interface {
	Write(s string)
}

type ReadWriter interface {
	Reader
	Writer
}

type Buffer struct {
	data []string
}

func (b *Buffer) Read() string {
	if len(b.data) == 0 {
		return ""
	}
	s := b.data[0]
	b.data = b.data[1:]
	return s
}

func (b *Buffer) Write(s string) {
	b.data = append(b.data, s)
}

type Temp float64

func (t Temp) String() string {
	return fmt.Sprintf("%.1f°C", float64(t))
}

type Pair struct {
	Key   string
	Value int
}

func (p Pair) String() string {
	return p.Key + "=" + fmt.Sprint(p.Value)
}

func pump(rw ReadWriter, msgs []string) []string {
	for _, m := range msgs {
		rw.Write(m)
	}
	var out []string
	for {
		s := rw.Read()
		if s == "" {
			break
		}
		out = append(out, s)
	}
	return out
}

func main() {
	svc := &Service{Logger: &Logger{prefix: "[svc] "}, Name: "api"}
	fmt.Println(svc.Handle("ping"), svc.Handle("pong"), svc.calls)
	for _, l := range svc.lines {
		fmt.Println(l)
	}
	buf := &Buffer{}
	fmt.Println(pump(buf, []string{"a", "b", "c"}))
	var t Temp = 21.5
	fmt.Println(t)
	fmt.Printf("%v and %s\n", t, Pair{"k", 3})
	ps := []Pair{{"a", 1}, {"b", 2}}
	fmt.Println(ps[0], len(ps))
}

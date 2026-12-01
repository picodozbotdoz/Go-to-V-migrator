package main

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"sort"
	"strings"
)

// field names that snake-case to the same V name
type Command struct {
	Args []string
	args []string
}

// String with a non-standard signature
type Op struct{ n int }

func (o *Op) String() (string, error) { return fmt.Sprint("op", o.n), nil }

const defDirective = 3

func merge[K comparable](s, t map[K]bool) map[K]bool {
	if s == nil {
		return maps.Clone(t)
	}
	maps.Copy(s, t)
	return s
}

type Ann struct {
	props map[string]bool
}

func (a *Ann) note(p map[string]bool) { a.props = merge(a.props, p) }

func zeroOf[T any]() T {
	return *new(T)
}

func conv[T string | []byte](b []byte) T { return T(b) }

type upper struct{ w io.Writer }

func (u upper) Write(p []byte) (int, error) { return u.w.Write(bytes.ToUpper(p)) }

func nested() (out []string) {
	defer func() {
		out = append(out, "outer")
		defer func() { out = append(out, "inner") }()
	}()
	return []string{"body"}
}

func main() {
	c := Command{Args: []string{"a"}, args: []string{"b", "c"}}
	fmt.Println(len(c.Args), len(c.args))

	s, err := (&Op{n: 2}).String()
	fmt.Println(s, err)

	d := 0
	d = defDirective
	{
		x := d + 1
		fmt.Println("block", x)
	}

	r, g, b := 1, 2, 3
	for _, v := range []*int{&r, &g, &b} {
		*v *= 10
	}
	fmt.Println(r, g, b)

	a := &Ann{}
	a.note(map[string]bool{"x": true})
	a.note(map[string]bool{"y": true})
	keys := make(sort.StringSlice, 0)
	for k := range a.props {
		keys = append(keys, k)
	}
	keys.Sort()
	fmt.Println(keys, a.props == nil)

	fmt.Println(zeroOf[int](), zeroOf[string]() == "", zeroOf[*Op]() == nil)
	fmt.Println(conv[string]([]byte("hi")), len(conv[[]byte]([]byte("hey"))))

	// anonymous struct hiding the writer's other methods
	var sb strings.Builder
	w := struct{ io.Writer }{upper{&sb}}
	fmt.Fprint(w, "shout")
	fmt.Println(sb.String())

	var buf bytes.Buffer
	buf.WriteString("line1\nline2\n")
	l1, _ := buf.ReadString('\n')
	l2, _ := buf.ReadString('\n')
	_, eof := buf.ReadString('\n')
	fmt.Printf("%q %q %v\n", l1, l2, eof)

	fmt.Fprintln(getOut(), "via call")
	fmt.Println(nested())
	extra()
}

func getOut() io.Writer { return os.Stdout }

type strVal string

func (s *strVal) String() string { return "sv:" + string(*s) }

func newStrVal(v string, p *string) *strVal {
	*p = v
	return (*strVal)(p)
}

func runesOf[T string | []rune](s T) int { return len([]rune(s)) }

func search[E interface{ [3]int | [4]int }](d []E, r int) (res E) {
	for _, e := range d {
		if r >= e[0] && r <= e[1] {
			return e
		}
	}
	return res
}

func checkErr(msg any) bool { return msg != nil }

func extra() {
	var noErr error
	fmt.Println(checkErr(noErr), checkErr(fmt.Errorf("x")))
	var target string
	sv := newStrVal("init", &target)
	*sv = "changed"
	fmt.Println(target, sv.String())
	fmt.Println(runesOf("héllo"), runesOf([]rune{1, 2}))
	fmt.Println(search([][3]int{{0, 5, 1}, {6, 9, 2}}, 7), search([][4]int{{0, 1, 2, 3}}, 9))
}

// Shapes from the full picoclaw build that V accepted but compiled to bad C.
package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"strings"
)

func CloneMap[M ~map[K]V, K comparable, V any](m M) M { return maps.Clone(m) }

type ExecErrs []string

func (e ExecErrs) Error() string { return "exec: " + strings.Join(e, ",") }

type execResp struct{ Errs ExecErrs }

func execute(fail bool) error {
	r := execResp{}
	if fail {
		r.Errs = ExecErrs{"a", "b"}
	}
	if r.Errs != nil {
		return &r.Errs
	}
	return nil
}

type upper struct{ s string }

func (u *upper) Read(p []byte) (int, error) { return copy(p, strings.ToUpper(u.s)), nil }

func wrap(r io.Reader) (*upper, error) {
	b := make([]byte, 8)
	n, _ := r.Read(b)
	return &upper{string(b[:n])}, nil
}

func readAll(r io.Reader) string {
	var err error
	r, err = wrap(r)
	if err != nil {
		return err.Error()
	}
	b := make([]byte, 8)
	n, _ := r.Read(b)
	var a any = r
	_, isUp := a.(*upper)
	return fmt.Sprint(string(b[:n]), isUp)
}

type FeatMap map[string]int

type LevelMap map[int]string

type Key interface{ Name() string }

type pub struct{ n string }

func (p *pub) Name() string { return "pub:" + p.n }

type priv struct{ n string }

func (p *priv) Name() string { return "priv:" + p.n }

func gen(fail bool) (*pub, *priv, error) {
	if fail {
		return nil, nil, errors.New("gen failed")
	}
	return &pub{"a"}, &priv{"b"}, nil
}

// return f() converting *T results into interfaces
func genKeys(fail bool) (Key, Key, error) { return gen(fail) }

func pair() (*pub, *priv) { return &pub{"c"}, &priv{"d"} }

func keys() (Key, Key) { return pair() }

// fixed-array var of slices and of consts
var seeds = [4][]byte{{0}, {1}, {2}, {3}}

const p1, p2 = 11, 13

var primes = [2]uint64{p1, p2}

// Clone on a map type
type Header map[string][]string

func (h Header) Clone() Header {
	out := Header{}
	for k, v := range h {
		out[k] = append([]string(nil), v...)
	}
	return out
}

type Resp struct{ Header Header }

type Params map[string]any

type Req struct{ curl *string }

func reqLog(r *Req) string {
	log := "req"
	if r.curl == nil {
		r.curl = new(string)
	}
	*r.curl = "curl -X GET"
	log += "~~~\n" + "\t" + *r.curl + "\n"
	return log
}

// a struct fn field with a variadic of a map type
type VK struct {
	Handler func(method string, params ...Params) int
}

func (vk *VK) Run(p Params) int {
	q := Params{"x": 1}
	return vk.Handler("execute", p, q)
}

// &T{} of a fixed-array type, several at once
type Elt [4]byte

func fill() int {
	a, b, c := &Elt{}, &Elt{}, &Elt{}
	a[0], b[1], c[2] = 1, 2, 3
	return int(a[0] + b[1] + c[2])
}

func sortHeaders(hs [][2]string) {
	for i := 1; i < len(hs); i++ {
		for j := i; j > 0; j-- {
			jj := j - 1
			if hs[j][0] < hs[jj][0] {
				hs[jj], hs[j] = hs[j], hs[jj]
			}
		}
	}
}

var ifaceType = reflect.TypeOf((*interface{})(nil)).Elem()

func encodeHook() int { return 1 }

var hookPtr = reflect.ValueOf(encodeHook).Pointer()

var errType = reflect.TypeOf((*error)(nil)).Elem()

func main() {
	fmt.Println(ifaceType.Kind(), errType.Kind(), errType.Name(), hookPtr != 0)
	fmt.Println(execute(true), execute(false) == nil)
	fmt.Println(readAll(strings.NewReader("gzip")))
	fm := CloneMap(FeatMap{"x": 1})
	lm := CloneMap(LevelMap{2: "y"})
	fmt.Println(fm["x"], lm[2])
	hs := [][2]string{{"b", "2"}, {"c", "3"}, {"a", "1"}}
	sortHeaders(hs)
	fmt.Println(hs)
	k1, k2, err := genKeys(false)
	fmt.Println(k1.Name(), k2.Name(), err)
	_, _, err = genKeys(true)
	fmt.Println(err)
	a, b := keys()
	fmt.Println(a.Name(), b.Name())
	fmt.Println(len(seeds), seeds[2][0], primes[0]+primes[1])
	r := &Resp{Header: Header{"A": {"1"}}}
	h := r.Header.Clone()
	h["A"][0] = "2"
	fmt.Println(r.Header["A"][0], h["A"][0])
	vk := &VK{Handler: func(m string, ps ...Params) int { return len(m) + len(ps) }}
	fmt.Println(vk.Run(Params{}))
	fmt.Println(fill(), strings.Repeat("-", 3))
	line := fmt.Appendf(nil, "%s %x\n", "lbl", []byte{1, 2})
	fmt.Print(string(line))
	fmt.Print(reqLog(&Req{}))
}

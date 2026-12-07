package main

import (
	"errors"
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"unsafe"
)

// map[string]any is lowered to a PMap here (a map of such maps exists), so
// *map[string]any must stay a pointer through interfaces and reflect.
var keep map[string]map[string]any

func decode(s string, out any) error {
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer {
		return fmt.Errorf("non-pointer %s", rv.Type())
	}
	ev := rv.Elem()
	if ev.IsNil() {
		ev.Set(reflect.MakeMap(ev.Type()))
	}
	ev.SetMapIndex(reflect.ValueOf("a"), reflect.ValueOf(any(s)))
	return nil
}

// bbolt views its mmap as a huge array pointer
const maxMapSize = 0xFFFFFFFFFFFF

type db struct{ data *[maxMapSize]byte }

func (d *db) at(i int) byte { return d.data[i] }

type acc struct {
	Users  []string
	Groups []string
}

// cloneBotConfig: JSON round trip, then DeepEqual against the original
func jsonSlices() {
	for _, b := range []acc{{}, {Users: []string{}}, {Users: []string{"u"}}} {
		data, _ := json.Marshal(b)
		var out acc
		json.Unmarshal(data, &out)
		fmt.Println(string(data), reflect.DeepEqual(b, out), out.Users == nil)
	}
	x := acc{Users: []string{"a"}}
	json.Unmarshal([]byte(`{"Users":null}`), &x)
	fmt.Println(x.Users == nil)
}

type msg struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// session.strictPayload: a Decoder into an interface-typed target that
// callers pass as &struct{...}{}
func strictPayload(payload []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(payload))
	d.DisallowUnknownFields()
	return d.Decode(target)
}

func anonTargets() {
	var body struct {
		Message *msg `json:"message"`
	}
	err := strictPayload([]byte(`{"message":{"id":"m1","text":"hi"}}`), &body)
	fmt.Println(err, body.Message != nil && body.Message.ID == "m1", body.Message.Text)
	var other struct {
		N int `json:"n"`
	}
	fmt.Println(strictPayload([]byte(`{"n":3}`), &other), other.N)
	fmt.Println(strictPayload([]byte(`{"x":3}`), &other) != nil)
}

type withErr struct {
	Err error
	N   int
}

// reflect.DeepEqual over error fields (V-native error values)
func errFields() {
	a := withErr{Err: errors.New("x"), N: 1}
	b := withErr{Err: a.Err, N: 1}
	c := withErr{N: 1}
	d := withErr{Err: errors.New("y"), N: 1}
	fmt.Println(reflect.DeepEqual(a, b), reflect.DeepEqual(a, c), reflect.DeepEqual(c, withErr{N: 1}), reflect.DeepEqual(a, d))
	// transport diagnostics: reflect on an arbitrary error value
	v := reflect.ValueOf(a.Err)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	fmt.Println(v.Type().PkgPath() == "net/http", v.Kind() == reflect.Struct, reflect.ValueOf(a.Err).Interface().(error).Error())
	fmt.Println(reflect.DeepEqual(a, b), reflect.DeepEqual(a, d))
}

type verification struct {
	cmd    string
	passed bool
}

// completion report: a map read as the slice index of a store
func mapIndexLHS() {
	out := []verification{{cmd: "a"}, {cmd: "b"}}
	at := map[string]int{"a": 0, "b": 1}
	for _, c := range []string{"b", "a"} {
		out[at[c]].passed = c == "b"
	}
	fmt.Println(out)
}

func main() {
	mapIndexLHS()
	errFields()
	anonTargets()
	jsonSlices()
	buf := []byte("bolt")
	d := &db{data: (*[maxMapSize]byte)(unsafe.Pointer(&buf[0]))}
	fmt.Println(d.at(0), d.at(3))
	var m map[string]any
	fmt.Println(reflect.TypeOf(&m).Kind(), reflect.TypeOf(&m).Elem().Kind())
	if err := decode("v1", &m); err != nil {
		fmt.Println("err", err)
	}
	fmt.Println(len(m), m["a"])
	keep = map[string]map[string]any{"x": m}
	fmt.Println(len(keep["x"]))
}

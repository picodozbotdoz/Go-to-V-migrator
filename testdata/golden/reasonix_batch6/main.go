package main

import (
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

func main() {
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

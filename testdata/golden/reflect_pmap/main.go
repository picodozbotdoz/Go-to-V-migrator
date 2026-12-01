package main

import (
	"fmt"
	"reflect"
	"sort"
)

// nested map elements make map[string]any a reference map
var nested = map[string]map[string]any{}

type Chans map[string]*Ch

type Ch struct{ Token string }

type Cfg struct {
	Chans Chans
	Name  string
	Extra map[string]any
	Plain map[string]string
}

func collect(out *[]string, v reflect.Value) {
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		*out = append(*out, v.String())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			collect(out, v.Field(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			collect(out, v.MapIndex(k))
		}
	}
}

func main() {
	c := &Cfg{Name: "n", Extra: map[string]any{"a": "x", "b": "y"}, Plain: map[string]string{"p": "q"}, Chans: Chans{"tg": {Token: "t"}}}
	nested["c"] = c.Extra
	var out []string
	collect(&out, reflect.ValueOf(c))
	sort.Strings(out)
	fmt.Println(out)
	m := map[string]any{}
	rv := reflect.ValueOf(m)
	rv.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf(any("v")))
	fmt.Println(len(m), m["k"], rv.Len())
}

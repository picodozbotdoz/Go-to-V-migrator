package main

import (
	"fmt"
	"reflect"
	"time"
)

type Inner struct {
	N int `yaml:"n"`
}

type Config struct {
	Name    string            `json:"name" env:"NAME"`
	Port    int               `json:"port"`
	Debug   bool              `json:"debug,omitempty"`
	Tags    []string          `json:"tags"`
	Labels  map[string]string `json:"labels"`
	Inner   Inner
	Ptr     *Inner
	Timeout time.Duration
	Any     any
	private int
}

type Stringer interface{ String() string }

func (c Config) String() string { return c.Name }

func walk(v reflect.Value, depth int) {
	t := v.Type()
	pad := fmt.Sprintf("%*s", depth*2, "")
	switch v.Kind() {
	case reflect.Struct:
		fmt.Println(pad+"struct", t.Name(), t.NumField())
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			fmt.Println(pad+" field", f.Name, f.Type.String(), f.Tag.Get("json"), f.IsExported(), f.Anonymous)
			if f.IsExported() {
				walk(v.Field(i), depth+1)
			}
		}
	case reflect.Slice:
		fmt.Println(pad+"slice", v.Len(), t.Elem().Kind())
		for i := 0; i < v.Len(); i++ {
			walk(v.Index(i), depth+1)
		}
	case reflect.Map:
		fmt.Println(pad+"map", v.Len(), t.Key().Kind(), t.Elem().Kind())
		iter := v.MapRange()
		for iter.Next() {
			fmt.Println(pad+" key", iter.Key().Interface(), iter.Value().String())
		}
	case reflect.Ptr:
		if v.IsNil() {
			fmt.Println(pad + "nil ptr")
			return
		}
		walk(v.Elem(), depth+1)
	case reflect.Interface:
		if v.IsNil() {
			fmt.Println(pad + "nil iface")
			return
		}
		walk(v.Elem(), depth+1)
	case reflect.String:
		fmt.Println(pad+"string", v.String())
	case reflect.Int, reflect.Int64:
		fmt.Println(pad+"int", v.Int(), t.String())
	case reflect.Bool:
		fmt.Println(pad+"bool", v.Bool())
	default:
		fmt.Println(pad+"other", v.Kind().String())
	}
}

func main() {
	c := Config{Name: "pico", Port: 8080, Tags: []string{"a", "b"}, Labels: map[string]string{"k": "v"}, Inner: Inner{3}, Timeout: time.Second, Any: 42}
	walk(reflect.ValueOf(c), 0)
	walk(reflect.ValueOf(&c), 0)

	v := reflect.ValueOf(&c).Elem()
	v.FieldByName("Name").SetString("changed")
	v.Field(1).SetInt(9090)
	v.FieldByName("Tags").Set(reflect.Append(v.FieldByName("Tags"), reflect.ValueOf("c")))
	p := reflect.New(reflect.TypeOf(Inner{}))
	p.Elem().Field(0).SetInt(7)
	v.FieldByName("Ptr").Set(p)
	m := reflect.MakeMap(reflect.TypeOf(map[string]string{}))
	m.SetMapIndex(reflect.ValueOf("x"), reflect.ValueOf("y"))
	v.FieldByName("Labels").Set(m)
	v.FieldByName("Any").Set(reflect.ValueOf("str"))
	fmt.Println(c.Name, c.Port, c.Tags, c.Ptr.N, c.Labels, c.Any, v.FieldByName("private").CanSet())

	st := reflect.TypeOf((*Stringer)(nil)).Elem()
	fmt.Println(reflect.TypeOf(c).Implements(st), reflect.TypeOf(Inner{}).Implements(st), st.Kind())
	fmt.Println(reflect.TypeOf(c) == reflect.TypeOf(Config{}), reflect.TypeOf(&c).Elem() == reflect.TypeOf(c))
	fmt.Println(reflect.DeepEqual([]int{1, 2}, []int{1, 2}), reflect.DeepEqual(map[string]int{"a": 1}, map[string]int{"a": 2}))
	fmt.Println(reflect.Zero(reflect.TypeOf(0)).Int(), reflect.ValueOf(nil).IsValid(), reflect.TypeOf(time.Second).String())
	var x any = &c
	fmt.Println(reflect.TypeOf(x).String(), reflect.ValueOf(x).Elem().FieldByName("Port").Interface())
}

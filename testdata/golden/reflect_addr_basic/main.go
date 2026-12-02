package main

import (
	"encoding"
	"fmt"
	"reflect"
)

type Tool struct {
	Enabled bool
	Max     int
	Name    string
}

func asText(f reflect.Value) encoding.TextUnmarshaler {
	if f.CanAddr() {
		f = f.Addr()
	}
	tm, ok := f.Interface().(encoding.TextUnmarshaler)
	if !ok {
		return nil
	}
	return tm
}

func main() {
	t := &Tool{Enabled: true, Max: 2, Name: "x"}
	v := reflect.ValueOf(t).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		fmt.Println(v.Type().Field(i).Name, asText(f) == nil)
		switch f.Kind() {
		case reflect.Bool:
			f.SetBool(false)
		case reflect.Int:
			f.SetInt(7)
		case reflect.String:
			f.SetString("y")
		}
	}
	fmt.Println(*t)
}

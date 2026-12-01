package reg

import "reflect"

var names = map[reflect.Type]string{}

func Register[T any](name string) {
	typ := reflect.TypeOf((*T)(nil)).Elem()
	names[typ] = name
}

func Name(v any) string { return names[reflect.TypeOf(v)] }

package main

import (
	"encoding/json"
	"fmt"
	"reflect"
)

type WA struct {
	Bridge string `json:"bridge"`
	Port   int    `json:"port"`
}

type TG struct {
	Token string `json:"token"`
}

var factory = map[string]any{
	"wa": WA{},
	"tg": (TG{}),
}

func newSettings(kind string) any {
	proto, ok := factory[kind]
	if !ok {
		return nil
	}
	return reflect.New(reflect.TypeOf(proto)).Interface()
}

func decode(data []byte, target any) error {
	return json.Unmarshal(data, target)
}

func main() {
	t := newSettings("wa")
	if err := decode([]byte(`{"bridge":"ws://x","port":3}`), t); err != nil {
		fmt.Println("err", err)
	}
	fmt.Printf("%+v\n", *t.(*WA))
	t2 := newSettings("tg")
	if err := decode([]byte(`{"token":"abc"}`), t2); err != nil {
		fmt.Println("err", err)
	}
	fmt.Println(t2.(*TG).Token)
}

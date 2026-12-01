// A struct field of pointer-to-pointer type (openai-go RequestConfig
// ResponseInto **http.Response): V's auto str() emitted invalid C.
package main

import "fmt"

type Resp struct{ Code int }

type Holder struct{ R *Resp }

type Config struct {
	Name string
	Into **Resp
}

func (c *Config) Fill() {
	if c.Into != nil {
		*c.Into = &Resp{Code: 200}
	}
}

func main() {
	h := &Holder{}
	c := &Config{Name: "x", Into: &h.R}
	c.Fill()
	fmt.Println(h.R.Code, c.Name)
	var a any = c
	_, ok := a.(*Config)
	fmt.Println(ok)
}

package main

import (
	"fmt"
	"net/url"
)

func main() {
	u, err := url.Parse("https://user:pa%20ss@api.example.com:8443/v1/chat/completions?model=gpt&x=1&x=2#frag")
	if err != nil {
		panic(err)
	}
	fmt.Println(u.Scheme, u.Host, u.Hostname(), u.Port(), u.Path, u.RawQuery, u.Fragment)
	fmt.Println(u.User.Username())
	p, ok := u.User.Password()
	fmt.Println(p, ok)
	q := u.Query()
	fmt.Println(q.Get("model"), q["x"], q.Has("y"))
	q.Set("y", "a b&c")
	q.Add("x", "3")
	q.Del("model")
	u.RawQuery = q.Encode()
	fmt.Println(u.String())
	fmt.Println(u.Redacted())

	ref, _ := url.Parse("../models?limit=5")
	fmt.Println(u.ResolveReference(ref))
	fmt.Println(url.QueryEscape("a b/c?d=é"), url.PathEscape("a b/c?d"))
	s, err := url.QueryUnescape("a+b%2Fc%3F")
	fmt.Println(s, err)
	_, err = url.QueryUnescape("%zz")
	fmt.Println(err)
	_, err = url.Parse("http://[::1")
	fmt.Println(err)
	_, err = url.Parse(":foo")
	fmt.Println(err)
	j, err := url.JoinPath("https://h.io/a/", "b", "../c", "d")
	fmt.Println(j, err)
	r, err := url.ParseRequestURI("/path?a=1")
	fmt.Println(r.Path, r.RawQuery, err, r.IsAbs())
	v := url.Values{}
	v.Set("b", "2")
	v.Set("a", "1")
	fmt.Println(v.Encode(), len(v))
	pv, _ := url.ParseQuery("k=v1&k=v2&z=%41")
	fmt.Println(pv["k"], pv.Get("z"))
	u2 := &url.URL{Scheme: "http", Host: "localhost:8080", Path: "/a b"}
	fmt.Println(u2, u2.EscapedPath(), u2.RequestURI())
}

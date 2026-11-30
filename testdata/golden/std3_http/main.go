package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type api struct{ hits int }

func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.hits++
	w.Header().Set("X-Hits", fmt.Sprint(a.hits))
	fmt.Fprintf(w, "api %s %s", r.Method, r.URL.Path)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, "hi "+name+" "+r.Header.Get("X-Test"))
	})
	mux.HandleFunc("POST /echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"got": m["k"], "len": r.ContentLength})
	})
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "item=%s", r.PathValue("id"))
	})
	a := &api{}
	mux.Handle("/api/", a)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	srv := &http.Server{Handler: mux, ReadTimeout: 5 * time.Second}
	go srv.Serve(ln)
	base := "http://" + ln.Addr().String()

	client := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequest("GET", base+"/hello?name=ann", nil)
	req.Header.Set("X-Test", "yes")
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(resp.StatusCode, resp.Status, resp.Header.Get("Content-Type"), string(body))

	resp, _ = http.Post(base+"/echo", "application/json", strings.NewReader(`{"k":"v"}`))
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(resp.StatusCode, strings.TrimSpace(string(body)))

	resp, _ = http.Post(base+"/echo", "application/json", strings.NewReader(`{bad`))
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("%d %q\n", resp.StatusCode, body)

	for _, p := range []string{"/items/42", "/api/x", "/api/y", "/missing"} {
		resp, err = http.Get(base + p)
		if err != nil {
			panic(err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("%s %d %q %s\n", p, resp.StatusCode, body, resp.Header.Get("X-Hits"))
	}
	resp, _ = http.Get(base + "/echo")
	fmt.Println(resp.StatusCode)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, base+"/hello", nil)
	resp, err = http.DefaultClient.Do(req)
	fmt.Println(err, resp.StatusCode)
	resp.Body.Close()
	srv.Shutdown(context.Background())
	fmt.Println(http.StatusText(404), http.CanonicalHeaderKey("x-foo-bar"))
}

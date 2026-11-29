package main

import (
	"errors"
	"fmt"
	"strconv"
)

var ErrNotFound = errors.New("not found")

type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

func find(m map[string]int, k string) (int, error) {
	v, ok := m[k]
	if !ok {
		return 0, ErrNotFound
	}
	return v, nil
}

func parse(line int, s string) (int, error) {
	if s == "" {
		return 0, &ParseError{line, "empty"}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("line %d: bad number %q", line, s)
	}
	return n, nil
}

func sumAll(items []string) (int, error) {
	total := 0
	for i, it := range items {
		n, err := parse(i+1, it)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func validate(n int) error {
	if n < 0 {
		return errors.New("negative")
	}
	return nil
}

func check(n int) error {
	if err := validate(n); err != nil {
		return fmt.Errorf("check failed: %v", err)
	}
	return nil
}

func mustPositive(n int) (result int, err error) {
	err = validate(n)
	if err != nil {
		return
	}
	result = n * 10
	return
}

func main() {
	m := map[string]int{"a": 1}
	if v, err := find(m, "a"); err == nil {
		fmt.Println("found", v)
	}
	_, err := find(m, "b")
	fmt.Println(err, err == ErrNotFound)
	t, err := sumAll([]string{"1", "2", "3"})
	fmt.Println(t, err)
	_, err = sumAll([]string{"1", ""})
	fmt.Println("err:", err)
	_, err = sumAll([]string{"x"})
	fmt.Println("err:", err)
	fmt.Println(check(5), check(-1))
	r, err := mustPositive(4)
	fmt.Println(r, err)
	r, err = mustPositive(-4)
	fmt.Println(r, err)
	if err := validate(-2); err != nil {
		fmt.Println("validate:", err.Error())
	}
}

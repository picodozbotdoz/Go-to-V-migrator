package main

import (
	"errors"
	"fmt"
)

// Reasonix's executeOne: `result, err = a.interceptToolAfter(ctx, call,
// result, err)` passes the error variable it also assigns.
func dispatch(fail bool) (string, error) {
	if fail {
		return "partial", errors.New("FS_NOT_FOUND")
	}
	return "ok", nil
}

func intercept(result string, err error) (string, error) {
	if err != nil {
		return result + "!", err
	}
	return result, nil
}

func run(fail bool) {
	var result string
	var err error
	result, err = dispatch(fail)
	result, err = intercept(result, err)
	fmt.Println(result, err)
}

func main() {
	run(false)
	run(true)
}

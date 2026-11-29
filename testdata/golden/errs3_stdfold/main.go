package main

import (
	"errors"
	"fmt"
	"strconv"
)

var ErrBadNum = errors.New("bad number")
var ErrBadBool = errors.New("bad bool")
var ErrBadQuote = errors.New("bad quote")

// sequential folds with std calls (or-block returns explicit values)
func combo(s string) (string, error) {
	w, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return "", ErrBadNum
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return "", ErrBadNum
	}
	return fmt.Sprintf("%v-%d", w, n), nil
}

// propagate fold of a std call
func plainNum(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// fold inside a loop
func sumNums(items []string) int {
	total := 0
	for _, it := range items {
		n, err := strconv.Atoi(it)
		if err != nil {
			continue
		}
		total += n
	}
	return total
}

// non-terminating error body with std call: real err var
func countBad(items []string) int {
	bad := 0
	for _, it := range items {
		_, err := strconv.Atoi(it)
		if err != nil {
			bad++
		}
	}
	return bad
}

// fold inside a switch case
func classify(tok string) string {
	switch tok {
	case "num":
		n, err := strconv.Atoi("42")
		if err != nil {
			return "never"
		}
		return "num" + fmt.Sprint(n)
	case "float":
		f, err := strconv.ParseFloat("2.5", 64)
		if err != nil {
			return "never"
		}
		return fmt.Sprintf("f%.1f", f)
	default:
		return "other"
	}
}

// NOT folded: error body reads the value var (Go contract: zero on error)
func showParse(s string) string {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Println("kept", v)
		return ErrBadNum.Error()
	}
	return "ok" + fmt.Sprint(v)
}

// two-LHS if-init with std call (no fold; errVar path)
func ifInit(s string) string {
	if v, err := strconv.Atoi(s); err != nil {
		return "e:" + ErrBadNum.Error()
	} else {
		return "v:" + fmt.Sprint(v)
	}
}

// unquote fold, error body carries err into a custom wrap
func unq(s string) (string, error) {
	out, err := strconv.Unquote(s)
	if err != nil {
		return "", fmt.Errorf("unq %v: %v", ErrBadQuote, err)
	}
	return out, nil
}

func main() {
	a, err := combo("1")
	fmt.Println(a, err)
	a, err = combo("true")
	fmt.Println(a, err)
	a, err = combo("9")
	fmt.Println(a, err)
	n, err := plainNum("17")
	fmt.Println(n, err)
	n, err = plainNum("x8")
	fmt.Println(n, err == nil)
	fmt.Println(sumNums([]string{"1", "zz", "3", ""}))
	fmt.Println(countBad([]string{"1", "zz", "3", ""}))
	fmt.Println(classify("num"))
	fmt.Println(classify("float"))
	fmt.Println(classify("zz"))
	fmt.Println(showParse("55"))
	fmt.Println(showParse("nope"))
	fmt.Println(ifInit("7"))
	fmt.Println(ifInit("q"))
	q, err := unq(`"hello"`)
	fmt.Println(q, err)
	q, err = unq("nope")
	fmt.Println(q, err)
}

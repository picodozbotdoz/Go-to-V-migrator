package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

func main() {
	s := "  Hello, World! Hello, Go!  "
	t := strings.TrimSpace(s)
	fmt.Println(strings.Count(t, "Hello"), strings.LastIndex(t, "Hello"), strings.IndexAny(t, "!,"), strings.ContainsAny(t, "xyz"))
	fmt.Println(strings.Fields(" a  b\tc\n"), len(strings.Split("a,b,,c", ",")), strings.SplitN("k=v=w", "=", 2), strings.SplitAfter("a,b,c", ","))
	fmt.Println(strings.Title("go lang"), strings.ToTitle("abc"), strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, "a1b2c3"))
	fmt.Println(strings.TrimLeft("xxabcxx", "x"), strings.TrimRight("xxabcxx", "x"), strings.TrimFunc("123abc456", unicode.IsDigit), strings.Trim("--a--", "-"))
	before, after, found := strings.Cut("key: value", ": ")
	fmt.Println(before, after, found)
	fmt.Println(strings.EqualFold("Go", "GO"), strings.HasPrefix(t, "Hello"), strings.HasSuffix(t, "Go!"), strings.Index(t, "World"))
	fmt.Println(strings.Replace("aaaa", "a", "b", 2), strings.ReplaceAll("aaaa", "a", "bb"), strings.Repeat("ab", 3))
	fmt.Println(strings.FieldsFunc("a1b2c3", unicode.IsDigit), strings.IndexFunc("abc1", unicode.IsDigit), strings.ContainsFunc("abc", unicode.IsUpper))
	var sb strings.Builder
	for i := 0; i < 3; i++ {
		fmt.Fprintf(&sb, "[%d]", i)
	}
	sb.WriteString("!")
	sb.WriteByte('?')
	sb.WriteRune('é')
	fmt.Println(sb.String(), sb.Len())
	r := strings.NewReplacer("<", "&lt;", ">", "&gt;")
	fmt.Println(r.Replace("<b>hi</b>"))
	fmt.Println(strings.Join([]string{"a", "b"}, "-"), strings.ToLower("ÀB"), strings.Compare("a", "b"))

	n, err := strconv.Atoi("123")
	fmt.Println(n, err)
	_, err = strconv.Atoi("12a")
	fmt.Println(err)
	f, _ := strconv.ParseFloat("3.25", 64)
	b, _ := strconv.ParseBool("true")
	fmt.Println(f, b, strconv.FormatFloat(1.5, 'f', 2, 64), strconv.Quote("a\"b"), strconv.FormatInt(255, 16))
	i64, err := strconv.ParseInt("-9000000000", 10, 64)
	fmt.Println(i64, err)

	dir, _ := os.MkdirTemp("", "go2v-std3")
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "sub", "notes.txt")
	fmt.Println(filepath.Base(p), filepath.Ext(p), filepath.Base(filepath.Dir(p)))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fmt.Println("mkdir:", err)
	}
	if err := os.WriteFile(p, []byte("line one\nline two\nline three\n"), 0o644); err != nil {
		fmt.Println("write:", err)
	}
	data, err := os.ReadFile(p)
	fmt.Println(len(data), err, strings.Count(string(data), "\n"))
	st, err := os.Stat(p)
	fmt.Println(err == nil, st.Size(), st.IsDir())
	_, err = os.Stat(filepath.Join(dir, "missing"))
	fmt.Println(os.IsNotExist(err))
	entries, _ := os.ReadDir(filepath.Dir(p))
	for _, e := range entries {
		fmt.Println("entry", e.Name())
	}
	os.Setenv("GO2V_TEST_VAR", "yes")
	fmt.Println(os.Getenv("GO2V_TEST_VAR"), os.Getenv("GO2V_NOPE") == "")
	v, ok := os.LookupEnv("GO2V_TEST_VAR")
	fmt.Println(v, ok)
	rel, _ := filepath.Rel("/a/b", "/a/b/c/d")
	fmt.Println(rel, filepath.Clean("/a/../b/./c/"), filepath.IsAbs("/x"), strings.Join(filepath.SplitList("a:b"), ","))
}

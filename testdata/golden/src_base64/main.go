// Exercises the translated encoding/base64 package: std/URL encodings,
// padding on/off, streaming Encoder/Decoder, and CorruptInputError.
package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

func main() {
	payload := []byte("Go->V base64 ✓")

	// std / URL / raw encodings
	fmt.Println("std:", base64.StdEncoding.EncodeToString(payload))
	fmt.Println("url:", base64.URLEncoding.EncodeToString(payload))
	fmt.Println("rawstd:", base64.RawStdEncoding.EncodeToString(payload))
	fmt.Println("rawurl:", base64.RawURLEncoding.EncodeToString(payload))

	// short inputs exercise every padding branch
	for _, s := range []string{"", "a", "ab", "abc", "abcd"} {
		e := base64.StdEncoding.EncodeToString([]byte(s))
		d, err := base64.StdEncoding.DecodeString(e)
		fmt.Printf("%q -> %s -> %q err=%v\n", s, e, d, err)
	}

	// EncodedLen / DecodedLen
	fmt.Println("elens:", base64.StdEncoding.EncodedLen(5), base64.RawStdEncoding.EncodedLen(5))
	fmt.Println("dlens:", base64.StdEncoding.DecodedLen(8), base64.RawURLEncoding.DecodedLen(7))

	// AppendEncode / AppendDecode
	buf := base64.StdEncoding.AppendEncode([]byte("pre-"), []byte("hi!"))
	fmt.Printf("append enc: %s\n", buf)
	back, err := base64.StdEncoding.AppendDecode([]byte("pre:"), []byte("aGgh"))
	fmt.Printf("append dec: %s err=%v\n", back, err)

	// custom alphabet + WithPadding + Strict
	custom := base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789*~")
	fmt.Println("custom:", custom.EncodeToString([]byte("hi")))
	strict := base64.StdEncoding.Strict()
	_, serr := strict.DecodeString("aGk=")
	fmt.Println("strict ok err==nil:", serr == nil)
	_, serr2 := strict.DecodeString("aGj=") // trailing bits not zero
	fmt.Println("strict trailing err!=nil:", serr2 != nil)

	// Decode error cases with CorruptInputError position (via the message;
	// errors.As on the boxed int64-based error type is not modelled)
	_, derr := base64.StdEncoding.DecodeString("a")
	fmt.Println("corrupt msg:", derr.Error() == "illegal base64 data at input byte 0")
	_, err = base64.StdEncoding.DecodeString("QUJD")
	fmt.Println("valid err:", err)

	// invalid char
	_, err = base64.StdEncoding.DecodeString("QU*D")
	fmt.Println("invalid char err!=nil:", err != nil)

	// streaming Encoder over a buffer
	var out bytes.Buffer
	enc := base64.NewEncoder(base64.StdEncoding, &out)
	_, werr := enc.Write([]byte("Go->V"))
	fmt.Println("enc write err:", werr == nil)
	// partial block: Close flushes padding
	cerr := enc.Close()
	fmt.Printf("closed: %q err=%v\n", out.String(), cerr == nil)

	// chunked write across the 1024-byte internal buffer
	big := bytes.Repeat([]byte("abcdefgh"), 100) // 800 bytes
	var out2 bytes.Buffer
	enc2 := base64.NewEncoder(base64.StdEncoding, &out2)
	enc2.Write(big[:300])
	enc2.Write(big[300:])
	enc2.Close()
	want := base64.StdEncoding.EncodeToString(big)
	fmt.Println("chunked equals:", out2.String() == want)

	// streaming Decoder (newline filtering)
	dec := base64.NewDecoder(base64.StdEncoding, strings.NewReader("R28tPlYg\nYmFzZTY0\nIA=="))
	got, derr := io.ReadAll(dec)
	fmt.Printf("decoded: %q err=%v\n", got, derr == nil)

	// decoder with newlines and padding spread across reads
	dec2 := base64.NewDecoder(base64.StdEncoding, strings.NewReader("Q\nW\nx\nh\ne\nQ\n=\n="))
	got2, derr2 := io.ReadAll(dec2)
	fmt.Printf("decoded2: %q err=%v\n", got2, derr2 == nil)

	// decoder on raw encoding
	dec3 := base64.NewDecoder(base64.RawURLEncoding, strings.NewReader("R28tPlYgYmFzZTY0"))
	got3, derr3 := io.ReadAll(dec3)
	fmt.Printf("decoded3: %q err=%v\n", got3, derr3)

	// decoder with corrupt input
	dec4 := base64.NewDecoder(base64.StdEncoding, strings.NewReader("QU*D"))
	got4, derr4 := io.ReadAll(dec4)
	fmt.Println("corrupt stream: err!=nil:", derr4 != nil, "got len:", len(got4))

	// large round trip through the streaming pair
	payload = bytes.Repeat([]byte("0123456789abcdef"), 64) // 1024 bytes
	var bigbuf bytes.Buffer
	benc := base64.NewEncoder(base64.StdEncoding, &bigbuf)
	benc.Write(payload)
	benc.Close()
	bdec := base64.NewDecoder(base64.StdEncoding, bytes.NewReader(bigbuf.Bytes()))
	rt, rerr := io.ReadAll(bdec)
	fmt.Println("big roundtrip:", bytes.Equal(rt, payload), "err:", rerr == nil, "enc len:", bigbuf.Len())
}

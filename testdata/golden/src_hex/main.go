// Exercises the translated encoding/hex package: Encode/Decode round trip,
// error cases, Append helpers, Dump and the streaming Encoder/Decoder.
package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

func main() {
	src := []byte("Go->V transpiler")
	enc := hex.EncodeToString(src)
	fmt.Println("encoded:", enc)

	dst := make([]byte, hex.EncodedLen(len(src)))
	n := hex.Encode(dst, src)
	fmt.Println("encode n:", n, string(dst))

	dec, err := hex.DecodeString(enc)
	fmt.Printf("decoded: %q err=%v ok=%v\n", dec, err, bytes.Equal(dec, src))

	// Decode into a pre-sized buffer
	dd := make([]byte, hex.DecodedLen(len(enc)))
	m, err := hex.Decode(dd, []byte(enc))
	fmt.Println("decode n:", m, err == nil, bytes.Equal(dd, src))

	// error cases: invalid byte (message carries %#U), odd length
	_, err = hex.DecodeString("zz")
	fmt.Println("invalid byte msg:", err.Error() == "encoding/hex: invalid byte: U+007A 'z'")
	_, err = hex.DecodeString("abcdz")
	fmt.Println("trailing z err:", err != nil)
	_, err = hex.DecodeString("abc")
	fmt.Println("odd length:", errors.Is(err, hex.ErrLength), err)

	// error reported even when a partial result exists (partial values are
	// dropped in the V result model, so only the error is observable)
	_, err = hex.Decode(make([]byte, 4), []byte("41424z"))
	fmt.Println("partial err!=nil:", err != nil)

	// AppendEncode / AppendDecode
	buf := []byte("prefix-")
	buf = hex.AppendEncode(buf, src)
	fmt.Println("append:", string(buf))
	back, err := hex.AppendDecode([]byte("keep:"), []byte(enc))
	fmt.Printf("append decode: %q err=%v\n", back, err)

	// Dumper with a custom WriteCloser (hexdump -C style output)
	fmt.Print(dumpBytes([]byte("Go->V")))
	fmt.Println("dump empty:", dumpBytes(nil) == "")
	long := bytes.Repeat([]byte("ab"), 21)
	d := dumpBytes(long)
	fmt.Println("dump lines:", strings.Count(d, "\n"), "dump len:", len(d))

	// streaming encoder through a buffer writer
	var b bytes.Buffer
	w := hex.NewEncoder(&b)
	wn, werr := w.Write(src)
	fmt.Println("encoder wrote:", wn, "err==nil:", werr == nil)
	fmt.Println("buffer equals encoding:", b.String() == enc)
	fmt.Println("empty write:", func() int { n, _ := w.Write(nil); return n }())

	// streaming decoder
	rd := hex.NewDecoder(strings.NewReader(enc))
	out, rerr := io.ReadAll(rd)
	fmt.Printf("decoder: %q err=%v\n", out, rerr)

	// odd-length stream errors with ErrUnexpectedEOF (the decoded partial
	// byte returned alongside the error is dropped in the V result model)
	rd = hex.NewDecoder(strings.NewReader("abc"))
	_, rerr = io.ReadAll(rd)
	fmt.Println("stream odd: io.ErrUnexpectedEOF:", errors.Is(rerr, io.ErrUnexpectedEOF))

	// invalid stream byte
	rd = hex.NewDecoder(strings.NewReader("zz"))
	out, rerr = io.ReadAll(rd)
	fmt.Println("stream invalid: out len:", len(out), "err!=nil:", rerr != nil)

	// larger round trip through the streaming pair
	payload := bytes.Repeat([]byte("0123456789abcdef"), 70) // 1120 bytes > bufferSize/2
	var bb bytes.Buffer
	hw := hex.NewEncoder(&bb)
	if _, e := hw.Write(payload); e != nil {
		fmt.Println("enc error", e)
	}
	hr := hex.NewDecoder(bytes.NewReader(bb.Bytes()))
	got, _ := io.ReadAll(hr)
	fmt.Println("big roundtrip:", bytes.Equal(got, payload), "enc len:", bb.Len())
}

// memWriter is a bytes-buffer-like io.WriteCloser for the Dumper test.
type memWriter struct {
	buf    bytes.Buffer
	closed bool
}

func (w *memWriter) Write(p []byte) (int, error) {
	if w.closed {
		return 0, errors.New("closed")
	}
	return w.buf.Write(p)
}

func (w *memWriter) Close() error {
	w.closed = true
	return nil
}

func dumpBytes(data []byte) string {
	w := &memWriter{}
	d := hex.Dumper(w)
	d.Write(data)
	d.Close()
	return w.buf.String()
}

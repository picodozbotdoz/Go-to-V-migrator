// Exercises the translated hash/fnv package through the go_hash shim
// interfaces: incremental writes, resets, Sum/Size/BlockSize and the
// 32/64/128 variants.
package main

import (
	"fmt"
	"hash"
	"hash/fnv"
)

func drain32(name string, h hash.Hash32, parts ...string) {
	h.Reset()
	for _, p := range parts {
		h.Write([]byte(p))
	}
	fmt.Printf("%s: %d size=%d bs=%d sum=%d\n", name, h.Sum32(), h.Size(), h.BlockSize(), h.Sum32())
}

func drain64(name string, h hash.Hash64, parts ...string) {
	h.Reset()
	for _, p := range parts {
		h.Write([]byte(p))
	}
	fmt.Printf("%s: %d size=%d bs=%d sum=%d\n", name, h.Sum64(), h.Size(), h.BlockSize(), h.Sum64())
}

func main() {
	// single write
	h32 := fnv.New32()
	h32.Write([]byte("hello world"))
	fmt.Println("fnv1-32:", h32.Sum32())

	h32a := fnv.New32a()
	h32a.Write([]byte("hello world"))
	fmt.Println("fnv1a-32:", h32a.Sum32())

	h64 := fnv.New64()
	h64.Write([]byte("hello world"))
	fmt.Println("fnv1-64:", h64.Sum64())

	h64a := fnv.New64a()
	h64a.Write([]byte("hello world"))
	fmt.Println("fnv1a-64:", h64a.Sum64())

	// incremental writes equal a single write (and Reset clears state)
	drain32("incr32", fnv.New32(), "hello ", "world")
	drain32("incr32a", fnv.New32a(), "hello ", "world")
	drain64("incr64", fnv.New64(), "hello ", "world")
	drain64("incr64a", fnv.New64a(), "hello ", "world")

	// byte-at-a-time
	b32 := fnv.New32a()
	for _, c := range []byte("incremental") {
		b32.Write([]byte{c})
	}
	fmt.Println("bytewise32a:", b32.Sum32())

	// Sum appends to the given slice (printed numerically: %q of bytes
	// with values >127 is not escaped by the V fmt mapping)
	h := fnv.New32a()
	h.Write([]byte("abc"))
	in := []byte{'X', 'Y'}
	out := h.Sum(in)
	fmt.Println("sum append:", out, "len:", len(out))

	// empty write, empty sum
	e := fnv.New32a()
	fmt.Println("empty:", e.Sum32())
	e.Write(nil)
	fmt.Println("after nil write:", e.Sum32())

	// polymorphic use: a slice of hashes through the Hash64 interface,
	// and one through the base Hash interface
	hashes := []hash.Hash64{fnv.New64(), fnv.New64a()}
	for i, hh := range hashes {
		hh.Write([]byte("polymorphic"))
		fmt.Printf("poly%d: %d\n", i, hh.Sum64())
	}
	var base hash.Hash = fnv.New64a()
	base.Reset()
	base.Write([]byte("base"))
	fmt.Printf("base: size=%d sum32=%v\n", base.Size(), base.Sum(nil))
}

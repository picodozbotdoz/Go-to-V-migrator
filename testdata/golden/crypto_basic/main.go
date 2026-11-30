package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func main() {
	h := sha256.Sum256([]byte("hello"))
	fmt.Println(hex.EncodeToString(h[:]))
	m := hmac.New(sha256.New, []byte("key"))
	m.Write([]byte("msg"))
	fmt.Println(hex.EncodeToString(m.Sum(nil)))
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, _ := cipher.NewGCM(blk)
	nonce := make([]byte, g.NonceSize())
	ct := g.Seal(nil, nonce, []byte("secret text"), nil)
	fmt.Println(hex.EncodeToString(ct))
	pt, err := g.Open(nil, nonce, ct, nil)
	fmt.Println(string(pt), err)
}

package main

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
)

func main() {
	fmt.Printf("%x\n", md5.Sum([]byte("abc")))
	fmt.Printf("%x\n", sha1.Sum([]byte("abc")))
	fmt.Printf("%x\n", sha512.Sum512([]byte("abc")))

	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sig := ed25519.Sign(priv, []byte("message"))
	fmt.Println(hex.EncodeToString(pub))
	fmt.Println(hex.EncodeToString(sig))
	fmt.Println(ed25519.Verify(pub, []byte("message"), sig), ed25519.Verify(pub, []byte("other"), sig))

	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	h := sha256.Sum256([]byte("hello"))
	s, err := ecdsa.SignASN1(rand.Reader, k, h[:])
	fmt.Println(err, ecdsa.VerifyASN1(&k.PublicKey, h[:], s))
	h[0] ^= 1
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:], s))

	a, _ := ecdh.X25519().GenerateKey(rand.Reader)
	b, _ := ecdh.X25519().GenerateKey(rand.Reader)
	s1, _ := a.ECDH(b.PublicKey())
	s2, _ := b.ECDH(a.PublicKey())
	fmt.Println(len(s1), hex.EncodeToString(s1) == hex.EncodeToString(s2))
}

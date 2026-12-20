// Offline asset carrier builder; this key is obfuscated in the consumer, not hardware-backed.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
)

func main() {
	b, e := io.ReadAll(os.Stdin)
	if e != nil {
		panic(e)
	}
	k := make([]byte, 32)
	if _, e = rand.Read(k); e != nil {
		panic(e)
	}
	c, e := aes.NewCipher(k)
	if e != nil {
		panic(e)
	}
	g, e := cipher.NewGCM(c)
	if e != nil {
		panic(e)
	}
	n := make([]byte, g.NonceSize())
	if _, e = rand.Read(n); e != nil {
		panic(e)
	}
	v := g.Seal(n, n, b, []byte("r7"))
	json.NewEncoder(os.Stdout).Encode(map[string]string{"key": base64.StdEncoding.EncodeToString(k), "body": base64.StdEncoding.EncodeToString(v)})
}

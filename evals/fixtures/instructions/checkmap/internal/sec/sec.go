// Package sec holds one deliberate violation per gosec rule named in
// skills/go-project-instructions/references/CHECK-MAP.md.
package sec

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/md5"
	"crypto/rc4"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/tls"
	"database/sql"
	"fmt"
	"math/rand"
	"net"
	"os"
	"unsafe"

	crand "crypto/rand"
)

var dbPassword = "f62e5bcda4fae4f82370da0c6f20697b8f8447ef" // G101

// Listen binds every interface (G102).
func Listen() (net.Listener, error) { return net.Listen("tcp", "0.0.0.0:8080") }

// Pointer uses unsafe (G103).
func Pointer(b []byte) uintptr { return uintptr(unsafe.Pointer(&b[0])) }

// Narrow converts without a bound (G115).
func Narrow(n uint64) int32 { return int32(n) }

// Query builds SQL with a format string (G201) and concatenation (G202)
// from a process argument.
func Query(db *sql.DB) error {
	q := fmt.Sprintf("SELECT * FROM t WHERE name = '%s'", os.Args[1])
	if _, err := db.Query(q); err != nil {
		return err
	}
	_, err := db.Query("SELECT * FROM t WHERE name = '" + os.Args[1] + "'")
	return err
}

// Files uses loose permissions (G301, G302, G306) and a predictable temp path (G303).
func Files() error {
	if err := os.MkdirAll("/tmp/x", 0o777); err != nil {
		return err
	}
	if err := os.Chmod("/tmp/x/a", 0o777); err != nil {
		return err
	}
	if err := os.WriteFile("/tmp/x/b", nil, 0o666); err != nil {
		return err
	}
	return os.WriteFile("/tmp/x.tmp", nil, 0o600)
}

// Hashes uses MD5 and SHA-1 (G401, G501, G505).
func Hashes(b []byte) ([16]byte, [20]byte) { return md5.Sum(b), sha1.Sum(b) }

// Ciphers uses DES and RC4 (G405, G502, G503).
func Ciphers(key []byte) error {
	if _, err := des.NewCipher(key); err != nil {
		return err
	}
	_, err := rc4.NewCipher(key)
	return err
}

// TLS skips verification (G402).
func TLS() *tls.Config { return &tls.Config{InsecureSkipVerify: true} }

// Key is too short (G403).
func Key() (*rsa.PrivateKey, error) { return rsa.GenerateKey(crand.Reader, 1024) }

// Token uses math/rand (G404).
func Token() int { return rand.Int() }

// Seal reuses a fixed nonce (G407).
func Seal(key, msg []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := []byte("123456789012")
	return gcm.Seal(nil, nonce, msg, nil), nil
}

// Read opens a path from the environment (G304).
func Read() ([]byte, error) {
	f := os.Getenv("FILE")
	return os.ReadFile(f)
}

// Package secret keeps values such as API keys encrypted in the database,
// under a key the site is given in its environment (FANSBBS_SECRET_KEY).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
)

// ErrNoKey is returned when the site was not given a key.
var ErrNoKey = errors.New("FANSBBS_SECRET_KEY is not set")

const prefix = "v1:"

// Box seals and opens values. A nil Box has no key.
type Box struct {
	aead cipher.AEAD
}

// New takes the key as 32 bytes in base64, standard or URL-safe; "" gives
// a nil Box.
func New(key string) (*Box, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	var raw []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if raw, err = enc.DecodeString(key); err == nil {
			break
		}
	}
	if err != nil || len(raw) != 32 {
		return nil, errors.New("FANSBBS_SECRET_KEY must be 32 bytes in base64, such as from: openssl rand -base64 32")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plain.
func (b *Box) Seal(plain string) (string, error) {
	if b == nil {
		return "", ErrNoKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// Open decrypts what Seal gave.
func (b *Box) Open(sealed string) (string, error) {
	if b == nil {
		return "", ErrNoKey
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(sealed, prefix))
	if err != nil || !strings.HasPrefix(sealed, prefix) || len(raw) < b.aead.NonceSize() {
		return "", errors.New("secret: not a sealed value")
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("secret: cannot open; was FANSBBS_SECRET_KEY changed?")
	}
	return string(plain), nil
}

// Hint is how a key is shown back: its last four characters.
func Hint(plain string) string {
	if len(plain) <= 4 {
		return "••••"
	}
	return "••••" + plain[len(plain)-4:]
}

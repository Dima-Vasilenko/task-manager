package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

var (
	ErrIncorrectCipher = errors.New("cipher too short")
	ErrIncorrectKey    = errors.New("incorrect key")
)

type ResponseEncryptor interface {
	Encrypt(plaintext []byte) ([]byte, error)
	Decrypt(ciphertext []byte) ([]byte, error)
}

type responseEncryptor struct {
	aead cipher.AEAD
}

func NewResponseEncryptor(k string) (ResponseEncryptor, error) {
	key, err := base64.StdEncoding.DecodeString(k)
	if err != nil {
		return nil, fmt.Errorf("decode encrypting key: %w", err)
	}

	if len(key) != 32 {
		return nil, ErrIncorrectKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating block: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating gcm: %w", err)
	}

	return &responseEncryptor{
		aead: gcm,
	}, nil
}

func (r *responseEncryptor) Encrypt(plaintext []byte) ([]byte, error) {

	nonce := make([]byte, r.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generating nonce: %w", err)
	}

	ciphertext := r.aead.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

func (r *responseEncryptor) Decrypt(ciphertext []byte) ([]byte, error) {
	nonceSize := r.aead.NonceSize()
	if len(ciphertext) < nonceSize+r.aead.Overhead() {
		return nil, ErrIncorrectCipher
	}

	nonce, data := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := r.aead.Open(nil, nonce, data, nil)
	if err != nil {
		return nil, fmt.Errorf("decripting data: %w", err)
	}
	return plaintext, nil
}

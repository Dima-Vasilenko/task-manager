package security

import (
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	cryptor, err := NewResponseEncryptor(key)
	if err != nil {
		t.Fatalf("error in creatin encryptor: %v", err)
	}
	text := "Some text"
	cipher, err := cryptor.Encrypt([]byte(text))
	if err != nil {
		t.Fatalf("error in decryption: %v", err)
	}

	decrText, err := cryptor.Decrypt(cipher)
	if err != nil {
		t.Fatalf("error in encryption: %v", err)
	}

	if string(decrText) != text {
		t.Errorf("recieve: %v, expect: %v", string(decrText), text)
	}
}

func TestSameSource(t *testing.T) {
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	cryptor, _ := NewResponseEncryptor(key)
	text := "Some text"
	text2 := "Some text1"
	cipher1, err := cryptor.Encrypt([]byte(text))
	if err != nil {
		t.Fatalf("error in decryption: %v", err)
	}

	cipher2, err := cryptor.Encrypt([]byte(text2))
	if err != nil {
		t.Fatalf("error in decryption: %v", err)
	}

	if string(cipher1) == string(cipher2) {
		t.Errorf("cipher must be not the same")
	}
}

func TestDecryptChanges(t *testing.T) {
	key := "mCyZZ/Ts8sGKECGu8MJ0zlQ3mUQjEUNAeEeIg1uXL8A="
	cryptor, _ := NewResponseEncryptor(key)
	text := "Some text"
	cipher, err := cryptor.Encrypt([]byte(text))
	if err != nil {
		t.Fatalf("error in decryption: %v", err)
	}
	cipher[20] = '1'
	decrText, err := cryptor.Decrypt(cipher)
	if err == nil {
		t.Errorf("changed cipher cant be the same like source: %v", decrText)
	}
}

// func TestEmptyPlainText()

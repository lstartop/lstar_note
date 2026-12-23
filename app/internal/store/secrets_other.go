//go:build !windows

package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"io"
	"os"
)

// nonWindowsKey derives a machine bound key; no OS key chain is available.
func machineKey() []byte {
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	sum := sha256.Sum256([]byte("md-git-notes|" + host + "|" + user))
	return sum[:]
}

// protectMaster wraps the random master key with the machine key (AES-GCM).
func protectMaster(key []byte) ([]byte, error) {
	block, err := aes.NewCipher(machineKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, key, nil), nil
}

// unprotectMaster reverses protectMaster.
func unprotectMaster(data []byte) ([]byte, error) {
	block, err := aes.NewCipher(machineKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, io.ErrUnexpectedEOF
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}

// secureStorageAvailable reports that no OS key chain is used.
func secureStorageAvailable() bool { return false }

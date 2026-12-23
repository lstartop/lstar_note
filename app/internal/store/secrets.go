package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"md-git-notes/internal/errs"
)

// SecretStore keeps provider tokens encrypted with AES-GCM (FR-2.5).
type SecretStore struct {
	mu     sync.Mutex
	path   string
	key    []byte
	secure bool
	data   map[string]string
}

// OpenSecretStore loads the encrypted blob and prepares the encryption key.
func OpenSecretStore(path string) (*SecretStore, error) {
	s := &SecretStore{path: path, data: map[string]string{}}
	keyPath := filepath.Join(filepath.Dir(path), "secrets.key")
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return nil, err
	}
	s.key = key
	s.secure = secureStorageAvailable()
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(raw, &s.data)
	}
	return s, nil
}

// Secure reports whether the master key lives in the OS key chain.
func (s *SecretStore) Secure() bool { return s.secure }

func loadOrCreateKey(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > 0 {
		if plain, derr := unprotectMaster(raw); derr == nil && len(plain) == 32 {
			return plain, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "生成密钥失败", err)
	}
	protected, err := protectMaster(key)
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, protected, 0o600); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "保存密钥失败", err)
	}
	return key, nil
}

func (s *SecretStore) flushLocked() error {
	payload, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return errs.Wrap(errs.CodeUnknown, "保存凭据失败", err)
	}
	return os.Rename(tmp, s.path)
}

// Get decrypts the token stored under key.
func (s *SecretStore) Get(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	enc, ok := s.data[key]
	if !ok || enc == "" {
		return "", errs.New(errs.CodeNotLoggedIn, "未登录或无 token")
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(raw) < 12 {
		return "", errs.New(errs.CodeTokenInvalid, "Token 数据损坏，请重新登录")
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", errs.New(errs.CodeUnknown, "解密失败")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", errs.New(errs.CodeUnknown, "解密失败")
	}
	plain, err := gcm.Open(nil, raw[:12], raw[12:], nil)
	if err != nil {
		return "", errs.New(errs.CodeTokenInvalid, "Token 解密失败，请重新登录")
	}
	return string(plain), nil
}

// Set encrypts and persists a token.
func (s *SecretStore) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return errs.New(errs.CodeUnknown, "加密失败")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return errs.New(errs.CodeUnknown, "加密失败")
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return errs.Wrap(errs.CodeUnknown, "加密失败", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(value), nil)
	s.data[key] = base64.StdEncoding.EncodeToString(sealed)
	return s.flushLocked()
}

// Delete removes a stored token.
func (s *SecretStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
	return s.flushLocked()
}

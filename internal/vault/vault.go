// Package vault encrypts linkz files with a password.
//
// An encrypted file is a PEM block (RFC 7468): base64 lines of 64
// characters between the lines
//
//	-----BEGIN LINKZ ENCRYPTED FILE-----
//	-----END LINKZ ENCRYPTED FILE-----
//
// The block's headers name the cipher and hold the parameters of the key
// derivation. The key is derived from the password with PBKDF2-SHA256 and a
// random salt; the data is sealed with AES-256-GCM, which also detects a
// wrong password or a damaged file. The body is the 12-byte nonce followed
// by the sealed data.
package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// BlockType is the type in the header and footer lines of an encrypted file.
const BlockType = "LINKZ ENCRYPTED FILE"

const (
	cipherName = "AES-256-GCM"
	kdfName    = "PBKDF2-SHA256"
	// iterations follows the OWASP advice for PBKDF2-SHA256 (2023). The key
	// is derived once per start, not per write.
	iterations = 600_000
	// maxIterations keeps a damaged header from stalling the start.
	maxIterations = 100_000_000
	saltSize      = 16
	keySize       = 32 // AES-256
)

var (
	// ErrWrongPassword is returned when an encrypted file cannot be opened
	// with the given password, or was changed after it was written.
	ErrWrongPassword = errors.New("wrong password or damaged file")
	// ErrMalformed is returned for a file that starts like an encrypted file
	// but cannot be read as one.
	ErrMalformed = errors.New("malformed encrypted file")
)

var header = []byte("-----BEGIN " + BlockType + "-----")

// IsEncrypted reports whether data starts with the header of an encrypted
// file, leading white space aside.
func IsEncrypted(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), header)
}

// Key encrypts data with a key derived from a password. It is safe for
// concurrent use.
type Key struct {
	aead       cipher.AEAD
	derived    []byte
	salt       []byte
	iterations int
}

const configPrefix = "$linkz$1$file$"

// ConfigValue returns the file-specific PBKDF2 key and its parameters.
// Protect this value like the file password.
func (k *Key) ConfigValue() string {
	return fmt.Sprintf("%s%d$%x$%x", configPrefix, k.iterations, k.salt, k.derived)
}

func configKey(value string) (*Key, error) {
	raw, ok := strings.CutPrefix(value, configPrefix)
	count, rest, _ := strings.Cut(raw, "$")
	saltHex, keyHex, _ := strings.Cut(rest, "$")
	iter, countErr := strconv.Atoi(count)
	salt, saltErr := hex.DecodeString(saltHex)
	key, keyErr := hex.DecodeString(keyHex)
	if !ok || countErr != nil || iter < 1 || iter > maxIterations || saltErr != nil || len(salt) == 0 || keyErr != nil || len(key) != keySize {
		return nil, errors.New("invalid Linkz file key")
	}
	return newKey(key, salt, iter)
}

// NewKey loads a stored key or derives a key from a password with a fresh salt.
func NewKey(password string) (*Key, error) {
	if strings.HasPrefix(password, "$linkz$") {
		return configKey(password)
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("new salt: %w", err)
	}
	return deriveKey(password, salt, iterations)
}

func deriveKey(password string, salt []byte, iter int) (*Key, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, iter, keySize)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	return newKey(key, salt, iter)
}

func newKey(key, salt []byte, iter int) (*Key, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("new cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("new cipher: %w", err)
	}
	return &Key{aead: aead, derived: key, salt: salt, iterations: iter}, nil
}

// Encrypt returns plain encrypted as a PEM block. Each call uses a new
// random nonce.
func (k *Key) Encrypt(plain []byte) []byte {
	nonce := make([]byte, k.aead.NonceSize())
	_, _ = rand.Read(nonce) // never fails, see crypto/rand.Read
	return pem.EncodeToMemory(&pem.Block{
		Type: BlockType,
		Headers: map[string]string{
			"Cipher":     cipherName,
			"KDF":        kdfName,
			"Iterations": strconv.Itoa(k.iterations),
			"Salt":       hex.EncodeToString(k.salt),
		},
		Bytes: k.aead.Seal(nonce, nonce, plain, nil),
	})
}

// Decrypt opens the encrypted file data with password. It returns the plain
// data and the key, which encrypts later versions with the same salt.
func Decrypt(data []byte, password string) ([]byte, *Key, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != BlockType {
		return nil, nil, fmt.Errorf("%w: no %s block", ErrMalformed, BlockType)
	}
	if len(bytes.TrimSpace(rest)) > 0 {
		return nil, nil, fmt.Errorf("%w: data after the end line", ErrMalformed)
	}
	if block.Headers["Cipher"] != cipherName || block.Headers["KDF"] != kdfName {
		return nil, nil, fmt.Errorf("%w: unsupported cipher %q with key derivation %q", ErrMalformed, block.Headers["Cipher"], block.Headers["KDF"])
	}
	iter, err := strconv.Atoi(block.Headers["Iterations"])
	if err != nil || iter < 1 || iter > maxIterations {
		return nil, nil, fmt.Errorf("%w: bad Iterations %q", ErrMalformed, block.Headers["Iterations"])
	}
	salt, err := hex.DecodeString(block.Headers["Salt"])
	if err != nil || len(salt) == 0 {
		return nil, nil, fmt.Errorf("%w: bad Salt %q", ErrMalformed, block.Headers["Salt"])
	}
	var k *Key
	if strings.HasPrefix(password, "$linkz$") {
		k, err = configKey(password)
		if err == nil && (k.iterations != iter || !bytes.Equal(k.salt, salt)) {
			return nil, nil, ErrWrongPassword
		}
	} else {
		k, err = deriveKey(password, salt, iter)
	}
	if err != nil {
		return nil, nil, err
	}
	n := k.aead.NonceSize()
	if len(block.Bytes) < n+k.aead.Overhead() {
		return nil, nil, fmt.Errorf("%w: too short", ErrMalformed)
	}
	plain, err := k.aead.Open(nil, block.Bytes[:n], block.Bytes[n:], nil)
	if err != nil {
		return nil, nil, ErrWrongPassword
	}
	return plain, k, nil
}

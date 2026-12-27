package server

import (
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const passwordPrefix = "$linkz$1$"

// DigestPassword stores the two HA1 values required by the browsers Linkz
// supports. They are scoped to a user and realm, and must be kept secret.
func DigestPassword(user, password string) string {
	input := user + ":" + AuthRealm + ":" + password
	return passwordPrefix + user + "$" + hexHash(sha256.New, input) + "$" + hexHash(md5.New, input)
}

func digestKeys(user, value string) (map[string]string, error) {
	if !strings.HasPrefix(value, "$linkz$") {
		value = DigestPassword(user, value)
	}
	pair, ok := strings.CutPrefix(value, passwordPrefix+user+"$")
	sha, legacy, found := strings.Cut(pair, "$")
	if !ok || !found || !validHex(sha, sha256.Size) || !validHex(legacy, md5.Size) {
		return nil, errors.New("invalid Linkz digest hash or wrong user")
	}
	return map[string]string{"SHA-256": sha, "MD5": legacy}, nil
}

func validHex(s string, size int) bool {
	if len(s) != size*2 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// AdminPassword derives the key used to approve upgrades. Only its salt
// accompanies the challenge sent to clients.
func AdminPassword(password string) (string, error) {
	salt := rand.Text()
	key, err := adminKey(password, salt)
	if err != nil {
		return "", err
	}
	return passwordPrefix + "admin$" + salt + "$" + hex.EncodeToString(key), nil
}

func adminKey(password, salt string) ([]byte, error) {
	if salt == "" { // Servers configured with a legacy cleartext password.
		return []byte(password), nil
	}
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600_000, sha256.Size)
	if err != nil {
		return nil, fmt.Errorf("derive admin key: %w", err)
	}
	return key, nil
}

func parseAdmin(value string) (string, []byte, error) {
	if !strings.HasPrefix(value, "$linkz$") {
		return "", []byte(value), nil
	}
	pair, ok := strings.CutPrefix(value, passwordPrefix+"admin$")
	salt, encoded, found := strings.Cut(pair, "$")
	if !ok || !found || len(salt) < 16 || !validHex(encoded, sha256.Size) {
		return "", nil, errors.New("invalid Linkz admin hash")
	}
	key, err := hex.DecodeString(encoded)
	if err != nil {
		return "", nil, fmt.Errorf("decode admin key: %w", err)
	}
	return salt, key, nil
}

// ValidatePassword rejects damaged hashes before applying a configuration.
func ValidatePassword(name, value string) error {
	if !strings.HasPrefix(value, "$linkz$") {
		return nil
	}
	var err error
	switch name {
	case "password":
		_, err = digestKeys(ReadUser, value)
	case "write_password":
		_, err = digestKeys(WriteUser, value)
	case "admin_password":
		_, _, err = parseAdmin(value)
	default:
		return errors.New("unknown password setting")
	}
	return err
}

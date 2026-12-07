package vault

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fastKey keeps the tests quick; the iteration count is read from the file.
func fastKey(t *testing.T, password string) *Key {
	t.Helper()
	k, err := deriveKey(password, []byte("0123456789abcdef"), 1000)
	require.NoError(t, err)
	return k
}

func TestRoundTrip(t *testing.T) {
	plain := []byte(strings.Repeat(`{"bookmarks":[]}`, 20))
	k := fastKey(t, "secret")

	data := k.Encrypt(plain)

	require.True(t, IsEncrypted(data))
	assert.False(t, bytes.Contains(data, []byte("bookmarks")), "the plain text does not show")
	for line := range strings.Lines(string(data)) {
		assert.LessOrEqual(t, len(strings.TrimSuffix(line, "\n")), 80, "line %q", line)
	}
	assert.True(t, strings.HasSuffix(string(data), "-----END "+BlockType+"-----\n"))

	got, k2, err := Decrypt(data, "secret")
	require.NoError(t, err)
	assert.Equal(t, plain, got)
	assert.NotEqual(t, data, k.Encrypt(plain), "a new nonce every time")
	got, _, err = Decrypt(k2.Encrypt(plain), "secret")
	require.NoError(t, err, "the returned key writes files the password opens")
	assert.Equal(t, plain, got)
}

func TestNewKeyUsesNewSalt(t *testing.T) {
	a, err := NewKey("p")
	require.NoError(t, err)
	b, err := NewKey("p")
	require.NoError(t, err)
	assert.NotEqual(t, a.salt, b.salt)
	assert.Equal(t, iterations, a.iterations)
}

func TestDecryptFails(t *testing.T) {
	good := fastKey(t, "secret").Encrypt([]byte("{}"))
	lines := strings.Split(string(good), "\n")
	body := len(lines) - 3 // the last base64 line
	flipped := append([]string(nil), lines...)
	flipped[body] = strings.Map(func(r rune) rune {
		if r == 'A' {
			return 'B'
		}
		return 'A'
	}, flipped[body][:1]) + flipped[body][1:]

	tests := []struct {
		name     string
		data     string
		password string
		wantErr  error
	}{
		{name: "wrong password", data: string(good), password: "other", wantErr: ErrWrongPassword},
		{name: "changed data", data: strings.Join(flipped, "\n"), password: "secret", wantErr: ErrWrongPassword},
		{name: "no footer", data: strings.Join(lines[:len(lines)-2], "\n"), password: "secret", wantErr: ErrMalformed},
		{name: "unknown cipher", data: strings.Replace(string(good), cipherName, "ROT13", 1), password: "secret", wantErr: ErrMalformed},
		{name: "bad iterations", data: strings.Replace(string(good), "Iterations: 1000", "Iterations: -1", 1), password: "secret", wantErr: ErrMalformed},
		{name: "trailing data", data: string(good) + "x", password: "secret", wantErr: ErrMalformed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := Decrypt([]byte(tc.data), tc.password)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestIsEncrypted(t *testing.T) {
	assert.True(t, IsEncrypted([]byte("\n -----BEGIN "+BlockType+"-----\n")))
	assert.False(t, IsEncrypted([]byte(`{"bookmarks":[]}`)))
	assert.False(t, IsEncrypted([]byte("-----BEGIN CERTIFICATE-----\n")))
}

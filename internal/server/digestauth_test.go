package server

import (
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"hash"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// digestCreds are the client side of a Digest exchange.
type digestCreds struct {
	user, pass, realm, alg, qop, uri, nonce string
	// sendAlg is the algorithm parameter sent; empty omits it.
	sendAlg string
}

// header computes the Authorization header a client would send for method.
func (c digestCreds) header(method string) string {
	newHash := func() hash.Hash { return sha256.New() }
	if c.alg == "MD5" {
		newHash = md5.New
	}
	ha1 := hexHash(newHash, c.user+":"+c.realm+":"+c.pass)
	ha2 := hexHash(newHash, method+":"+c.uri)
	resp := hexHash(newHash, ha1+":"+c.nonce+":00000001:abc:"+c.qop+":"+ha2)
	h := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", qop=%s, nc=00000001, cnonce="abc", response="%s"`,
		c.user, c.realm, c.nonce, c.uri, c.qop, resp)
	if c.sendAlg != "" {
		h += ", algorithm=" + c.sendAlg
	}
	return h
}

// challengeNonce extracts the nonce from a Digest challenge.
func challengeNonce(t *testing.T, challenge string) string {
	t.Helper()
	p := parseDigestParams(strings.TrimPrefix(challenge, "Digest "))
	require.NotEmpty(t, p["nonce"], challenge)
	return p["nonce"]
}

func TestDigestAuth(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	valid := digestCreds{user: "read", pass: "s3cret", realm: "Linkz", alg: "SHA-256", sendAlg: "SHA-256", qop: "auth", uri: "/data?x=1"}

	tests := []struct {
		name string
		// edit changes the valid credentials; nil sends them unchanged.
		edit func(*digestCreds)
		// header replaces the computed Authorization header when set.
		header string
		// noAuth sends no Authorization header.
		noAuth bool
		// later is how long after the nonce was issued the request is sent.
		later     time.Duration
		want      int
		wantStale bool
	}{
		{name: "valid SHA-256", want: http.StatusOK},
		{name: "valid MD5", edit: func(c *digestCreds) { c.alg, c.sendAlg = "MD5", "MD5" }, want: http.StatusOK},
		{name: "algorithm omitted means MD5", edit: func(c *digestCreds) { c.alg, c.sendAlg = "MD5", "" }, want: http.StatusOK},
		{name: "nonce just within lifetime", later: NonceLifetime, want: http.StatusOK},
		{name: "no credentials", noAuth: true, want: http.StatusUnauthorized},
		{name: "basic auth", header: "Basic cmVhZDpzM2NyZXQ=", want: http.StatusUnauthorized},
		{name: "wrong password", edit: func(c *digestCreds) { c.pass = "wrong" }, want: http.StatusUnauthorized},
		{name: "wrong user", edit: func(c *digestCreds) { c.user = "admin" }, want: http.StatusUnauthorized},
		{name: "wrong realm", edit: func(c *digestCreds) { c.realm = "Other" }, want: http.StatusUnauthorized},
		{name: "unsupported algorithm", edit: func(c *digestCreds) { c.sendAlg = "SHA-512-256" }, want: http.StatusUnauthorized},
		{name: "algorithm mismatch", edit: func(c *digestCreds) { c.sendAlg = "MD5" }, want: http.StatusUnauthorized},
		{name: "qop auth-int", edit: func(c *digestCreds) { c.qop = "auth-int" }, want: http.StatusUnauthorized},
		{name: "uri of other resource", edit: func(c *digestCreds) { c.uri = "/ui/" }, want: http.StatusUnauthorized},
		{name: "nonce from before a restart", edit: func(c *digestCreds) { c.nonce = "1767268800.forged" }, want: http.StatusUnauthorized, wantStale: true},
		{name: "forged nonce with wrong password", edit: func(c *digestCreds) { c.nonce, c.pass = "1767268800.forged", "wrong" }, want: http.StatusUnauthorized},
		{name: "expired nonce", later: NonceLifetime + time.Second, want: http.StatusUnauthorized, wantStale: true},
		{name: "expired nonce with wrong password", edit: func(c *digestCreds) { c.pass = "wrong" }, later: NonceLifetime + time.Second, want: http.StatusUnauthorized},
	}

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := start
			h := digestAuth("s3cret", "", discardLogger(), func() time.Time { return now })(ok)

			// First request gets the challenge with a fresh nonce.
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/data?x=1", nil))
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			challenges := rec.Header().Values("WWW-Authenticate")
			require.Len(t, challenges, 2)
			assert.Contains(t, challenges[0], "algorithm=SHA-256")
			assert.Contains(t, challenges[1], "algorithm=MD5")

			creds := valid
			creds.nonce = challengeNonce(t, challenges[0])
			if tc.edit != nil {
				tc.edit(&creds)
			}
			now = start.Add(tc.later)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/data?x=1", nil)
			switch {
			case tc.header != "":
				req.Header.Set("Authorization", tc.header)
			case !tc.noAuth:
				req.Header.Set("Authorization", creds.header(http.MethodGet))
			}
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.want, rec.Code)
			if tc.want != http.StatusUnauthorized {
				return
			}
			for _, c := range rec.Header().Values("WWW-Authenticate") {
				assert.True(t, strings.HasPrefix(c, `Digest realm="Linkz", qop="auth", algorithm=`), c)
				assert.Equal(t, tc.wantStale, strings.HasSuffix(c, ", stale=true"), c)
			}
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.JSONEq(t, `{"error":"unauthorized"}`, rec.Body.String())
		})
	}
}

func TestParseDigestParams(t *testing.T) {
	got := parseDigestParams(`username="read", Realm="Li\"nkz", uri="/a,b", qop=auth, nc=00000001 ,response="ABC"`)

	assert.Equal(t, map[string]string{
		"username": "read",
		"realm":    `Li"nkz`,
		"uri":      "/a,b",
		"qop":      "auth",
		"nc":       "00000001",
		"response": "ABC",
	}, got)
}

func TestDigestAuthAccess(t *testing.T) {
	const (
		readPW  = "r3ad"
		writePW = "wr1te"
	)
	tests := []struct {
		name                  string
		readPassword, writePW string
		user                  string // "" sends no credentials
		method, path          string
		want                  int
		wantCanWrite          bool
	}{
		{name: "read only: anonymous read", readPassword: readPW, method: "GET", path: "/data", want: 401},
		{name: "read only: read user writes", readPassword: readPW, user: ReadUser, method: "POST", path: "/bookmarks/a/tags", want: 200, wantCanWrite: true},
		{name: "read only: write user unknown", readPassword: readPW, user: WriteUser, method: "GET", path: "/data", want: 401},

		{name: "write only: anonymous read", writePW: writePW, method: "GET", path: "/data", want: 200},
		{name: "write only: anonymous write", writePW: writePW, method: "POST", path: "/bookmarks/a/tags", want: 401},
		{name: "write only: anonymous login", writePW: writePW, method: "GET", path: LoginPath, want: 401},
		{name: "write only: write user writes", writePW: writePW, user: WriteUser, method: "POST", path: "/bookmarks/a/tags", want: 200, wantCanWrite: true},
		{name: "write only: write user reads", writePW: writePW, user: WriteUser, method: "GET", path: "/access", want: 200, wantCanWrite: true},
		{name: "write only: read user unknown", writePW: writePW, user: ReadUser, method: "POST", path: "/bookmarks/a/tags", want: 401},

		{name: "hashed read", readPassword: DigestPassword(ReadUser, readPW), writePW: DigestPassword(WriteUser, writePW), user: ReadUser, method: "GET", path: "/access", want: 200},
		{name: "hashed write", readPassword: DigestPassword(ReadUser, readPW), writePW: DigestPassword(WriteUser, writePW), user: WriteUser, method: "POST", path: "/bookmarks/a/edit", want: 200, wantCanWrite: true},
		{name: "both: anonymous read", readPassword: readPW, writePW: writePW, method: "GET", path: "/data", want: 401},
		{name: "both: read user reads", readPassword: readPW, writePW: writePW, user: ReadUser, method: "GET", path: "/access", want: 200},
		{name: "both: read user writes", readPassword: readPW, writePW: writePW, user: ReadUser, method: "POST", path: "/bookmarks/a/move", want: 403},
		{name: "both: read user login asks again", readPassword: readPW, writePW: writePW, user: ReadUser, method: "GET", path: LoginPath, want: 401},
		{name: "both: write user reads", readPassword: readPW, writePW: writePW, user: WriteUser, method: "GET", path: "/data", want: 200, wantCanWrite: true},
		{name: "both: write user writes", readPassword: readPW, writePW: writePW, user: WriteUser, method: "POST", path: "/bookmarks/a/edit", want: 200, wantCanWrite: true},
		{name: "both: write user login", readPassword: readPW, writePW: writePW, user: WriteUser, method: "GET", path: LoginPath, want: 200, wantCanWrite: true},
	}

	passwords := map[string]string{ReadUser: readPW, WriteUser: writePW}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotCanWrite bool
			ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotCanWrite = CanWrite(r.Context())
				w.WriteHeader(http.StatusOK)
			})
			h := DigestAuth(tc.readPassword, tc.writePW, discardLogger())(ok)

			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			if tc.user != "" {
				// Get a nonce from a challenge first.
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/bookmarks/x/tags", nil))
				require.Equal(t, http.StatusUnauthorized, rec.Code)
				creds := digestCreds{user: tc.user, pass: passwords[tc.user], realm: AuthRealm, alg: "SHA-256", sendAlg: "SHA-256", qop: "auth", uri: tc.path,
					nonce: challengeNonce(t, rec.Header().Get("WWW-Authenticate"))}
				req.Header.Set("Authorization", creds.header(tc.method))
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.want, rec.Code)
			if tc.want == http.StatusOK {
				assert.Equal(t, tc.wantCanWrite, gotCanWrite)
			}
			assert.Equal(t, tc.want == http.StatusUnauthorized, rec.Header().Get("WWW-Authenticate") != "")
		})
	}
}

func TestCanWriteWithoutAuth(t *testing.T) {
	assert.True(t, CanWrite(t.Context()))
}

package server

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// AuthRealm is the realm sent in the Digest auth challenge.
	AuthRealm = "Linkz"
	// ReadUser is the user name for the read password.
	ReadUser = "read"
	// WriteUser is the user name for the write password.
	WriteUser = "write"
	// NonceLifetime is how long a server nonce is accepted. Clients get a
	// stale=true challenge afterwards and retry without asking the user.
	NonceLifetime = 5 * time.Minute
)

// digestAlgorithm is a hash algorithm offered in the Digest challenge.
type digestAlgorithm struct {
	name string
	new  func() hash.Hash
}

// digestAlgorithms are offered in order of preference. MD5 is kept because
// some browsers (Safari) support nothing else.
var digestAlgorithms = []digestAlgorithm{
	{name: "SHA-256", new: sha256.New},
	{name: "MD5", new: md5.New},
}

// DigestAuth returns middleware that requires HTTP Digest auth (RFC 7616,
// qop=auth) in realm AuthRealm. Either password may be empty:
//
//   - readPassword, if set, is needed for every request as user ReadUser.
//     WriteUser is accepted for reading too.
//   - writePassword, if set, is needed for every write request (any method
//     but GET and HEAD, and GET LoginPath) as user WriteUser. If it is not
//     set, whoever may read may also write.
//
// Requests without the needed credentials get 401 Unauthorized with a
// challenge; ReadUser gets 403 Forbidden for writes, except on LoginPath,
// where the challenge lets the browser ask for the write password. Handlers
// learn from CanWrite whether the user may write. The returned handlers are
// safe for concurrent use if next is.
func DigestAuth(readPassword, writePassword string, logger *slog.Logger) func(http.Handler) http.Handler {
	return digestAuth(readPassword, writePassword, logger, time.Now)
}

// digestAuth is DigestAuth with a clock, for tests.
func digestAuth(readPassword, writePassword string, logger *slog.Logger, now func() time.Time) func(http.Handler) http.Handler {
	// Nonces are signed with a per-process key, so they need no server state
	// and become invalid on restart.
	key := []byte(rand.Text())
	// ha1 holds, per user with a password, the HA1 hash per algorithm.
	ha1 := make(map[string]map[string]string, 2)
	for user, password := range map[string]string{ReadUser: readPassword, WriteUser: writePassword} {
		if password == "" {
			continue
		}
		keys, err := digestKeys(user, password)
		if err != nil {
			logger.Error("invalid Digest hash", "user", user, "err", err)
			continue
		}
		ha1[user] = keys
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, stale := checkDigest(r, key, ha1, now(), logger)
			login := r.URL.Path == LoginPath
			write := login || (r.Method != http.MethodGet && r.Method != http.MethodHead)
			canRead := readPassword == "" || user != ""
			canWrite := canRead && (writePassword == "" || user == WriteUser)
			switch {
			case canRead && (canWrite || !write):
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), canWriteKey{}, canWrite)))
				return
			case user != "" && !login:
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "the read user may not change bookmarks"}, logger)
				return
			}
			nonce := makeNonce(key, now())
			for _, alg := range digestAlgorithms {
				challenge := `Digest realm="` + AuthRealm + `", qop="auth", algorithm=` + alg.name +
					`, nonce="` + nonce + `", charset=UTF-8`
				if stale {
					challenge += ", stale=true"
				}
				w.Header().Add("WWW-Authenticate", challenge)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			if _, err := io.WriteString(w, `{"error":"unauthorized"}`); err != nil {
				logger.Error("write unauthorized response", "err", err)
			}
		})
	}
}

// canWriteKey is the context key for CanWrite.
type canWriteKey struct{}

// CanWrite reports whether the user of the request with ctx may change
// bookmarks. Without DigestAuth, everyone may.
func CanWrite(ctx context.Context) bool {
	canWrite, ok := ctx.Value(canWriteKey{}).(bool)
	return canWrite || !ok
}

// checkDigest returns the user of a valid Digest Authorization header in r,
// or "". stale is true when the credentials were right but the nonce has
// expired or is not from this process; user is "" then.
func checkDigest(r *http.Request, key []byte, ha1 map[string]map[string]string, now time.Time, logger *slog.Logger) (user string, stale bool) {
	scheme, rest, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Digest") {
		return "", false
	}
	p := parseDigestParams(rest)

	alg := strings.ToUpper(p["algorithm"])
	if alg == "" {
		alg = "MD5" // RFC 7616 default
	}
	var algorithm *digestAlgorithm
	for i := range digestAlgorithms {
		if digestAlgorithms[i].name == alg {
			algorithm = &digestAlgorithms[i]
		}
	}
	if algorithm == nil || p["realm"] != AuthRealm || p["qop"] != "auth" ||
		p["nc"] == "" || p["cnonce"] == "" || p["uri"] != r.RequestURI {
		logger.Warn("rejected malformed digest credentials", "remote", r.RemoteAddr)
		return "", false
	}

	userHA1, known := ha1[p["username"]]
	ha2 := hexHash(algorithm.new, r.Method+":"+p["uri"])
	want := hexHash(algorithm.new, userHA1[algorithm.name]+":"+p["nonce"]+":"+p["nc"]+":"+p["cnonce"]+":auth:"+ha2)
	if !known || !hmac.Equal([]byte(want), []byte(strings.ToLower(p["response"]))) {
		logger.Warn("rejected invalid credentials", "user", p["username"], "remote", r.RemoteAddr)
		return "", false
	}

	// shortcut: nc is not tracked, so a captured request can be replayed
	// until its nonce expires; track nonce counts if that ever matters.
	valid, expired := checkNonce(key, p["nonce"], now)
	// The password is right, so ask for a new nonce only. An invalid one is
	// usually from before a restart.
	if !valid || expired {
		return "", true
	}
	return p["username"], false
}

// makeNonce returns "<unix time>.<HMAC of it>".
func makeNonce(key []byte, now time.Time) string {
	ts := strconv.FormatInt(now.Unix(), 10)
	return ts + "." + nonceMAC(key, ts)
}

// checkNonce reports whether nonce was made by makeNonce with key, and
// whether it is older than NonceLifetime.
func checkNonce(key []byte, nonce string, now time.Time) (valid, expired bool) {
	ts, mac, found := strings.Cut(nonce, ".")
	if !found || !hmac.Equal([]byte(mac), []byte(nonceMAC(key, ts))) {
		return false, false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false, false
	}
	age := now.Sub(time.Unix(unix, 0))
	return true, age < 0 || age > NonceLifetime
}

func nonceMAC(key []byte, ts string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(ts)) // hash.Hash.Write never returns an error
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func hexHash(newHash func() hash.Hash, s string) string {
	h := newHash()
	h.Write([]byte(s)) // hash.Hash.Write never returns an error
	return hex.EncodeToString(h.Sum(nil))
}

// parseDigestParams parses the comma-separated key=value list of a Digest
// Authorization header. Values may be quoted; keys are lowercased.
func parseDigestParams(s string) map[string]string {
	params := make(map[string]string)
	for {
		s = strings.TrimLeft(s, " \t,")
		k, rest, found := strings.Cut(s, "=")
		if !found {
			return params
		}
		k = strings.ToLower(strings.TrimSpace(k))
		rest = strings.TrimLeft(rest, " \t")

		var v strings.Builder
		if strings.HasPrefix(rest, `"`) {
			i := 1
			for ; i < len(rest) && rest[i] != '"'; i++ {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
				}
				v.WriteByte(rest[i])
			}
			s = rest[min(i+1, len(rest)):]
		} else {
			end := strings.IndexByte(rest, ',')
			if end < 0 {
				end = len(rest)
			}
			v.WriteString(strings.TrimSpace(rest[:end]))
			s = rest[end:]
		}
		params[k] = v.String()
	}
}

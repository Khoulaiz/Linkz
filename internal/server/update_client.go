package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Update asks the running local standalone server to install the latest stable
// release. The server owns the executable and restarts with its original args.
func Update(ctx context.Context, port uint16, password, writePassword string, prompt func() ([]byte, error)) (string, error) {
	return update(ctx, port, password, writePassword, prompt, releaseClient())
}

func update(ctx context.Context, port uint16, password, writePassword string, prompt func() ([]byte, error), github *http.Client) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	local := updateClient{
		origin: fmt.Sprintf("http://127.0.0.1:%d", port),
		user:   ReadUser, password: password,
		client: &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	defer local.client.CloseIdleConnections()
	if writePassword != "" {
		local.user, local.password = WriteUser, writePassword
	}
	info, err := local.access(ctx)
	if err != nil {
		return "", fmt.Errorf("check running Linkz at %s: %w", local.origin, err)
	}
	switch info.Installation.Kind {
	case "standalone":
	case "homebrew":
		return "", errors.New("Homebrew installation detected, run brew update && brew upgrade --cask linkz")
	default:
		return "", errors.New("requires a standalone installation and local write access, check -config and -port")
	}
	current := versionTag(info.Version)
	if !semver.IsValid(current) {
		return "", fmt.Errorf("invalid running version %q", info.Version)
	}
	release, err := latestRelease(ctx, github)
	if err != nil {
		return "", err
	}
	if semver.Compare(release.Tag, current) <= 0 {
		return "Linkz " + current + " is up to date.", nil
	}
	if challenge := info.Installation.AdminChallenge; challenge != "" {
		password, err := prompt()
		if err != nil {
			return "", fmt.Errorf("read admin password: %w", err)
		}
		key, err := adminKey(string(password), info.Installation.AdminSalt)
		clear(password)
		if err != nil {
			return "", err
		}
		local.challenge = challenge
		local.proof = adminProof(key, challenge, release.Tag)
		clear(key)
	}
	resp, err := local.request(ctx, http.MethodPost, "/upgrade", release.Tag)
	if err != nil {
		return "", fmt.Errorf("request upgrade: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		var failure struct{ Error string }
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure); err != nil || failure.Error == "" {
			return "", fmt.Errorf("upgrade failed: %s", resp.Status)
		}
		return "", fmt.Errorf("upgrade failed: %s", failure.Error)
	}

	// A 202 confirms replacement, but the new process may still fail to start.
	wait, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-wait.Done():
			return "", fmt.Errorf("installed %s but could not confirm restart, check the server log: %w", release.Tag, wait.Err())
		case <-tick.C:
			if running, err := local.access(wait); err == nil && versionTag(running.Version) == release.Tag {
				return "Linkz " + release.Tag + " is running.", nil
			}
		}
	}
}

type updateClient struct {
	client                 *http.Client
	origin, user, password string
	challenge, proof       string
}

type updateAccess struct {
	Version      string
	Installation installation
}

func (c updateClient) access(ctx context.Context) (updateAccess, error) {
	var info updateAccess
	resp, err := c.request(ctx, http.MethodGet, "/access", "")
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("access denied (%s), check the server config and passwords", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&info); err != nil {
		return info, fmt.Errorf("read Linkz version: %w", err)
	}
	return info, nil
}

func (c updateClient) request(ctx context.Context, method, path, tag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, nil)
	if err != nil {
		return nil, fmt.Errorf("create local request: %w", err)
	}
	if tag != "" {
		req.Header.Set("Origin", c.origin)
		req.Header.Set("X-Linkz-Upgrade", "1")
		req.Header.Set("X-Linkz-Release", tag)
		if c.challenge != "" {
			req.Header.Set("X-Linkz-Challenge", c.challenge)
			req.Header.Set("X-Linkz-Proof", c.proof)
		}
	}
	if c.password != "" {
		// /login challenges writers even when /access allows anonymous reads.
		login, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+LoginPath, nil)
		if err != nil {
			return nil, fmt.Errorf("create login request: %w", err)
		}
		resp, err := c.client.Do(login)
		if err != nil {
			return nil, fmt.Errorf("request local login: %w", err)
		}
		defer resp.Body.Close()
		challenge, ok := strings.CutPrefix(resp.Header.Get("WWW-Authenticate"), "Digest ")
		p := parseDigestParams(challenge)
		if resp.StatusCode != http.StatusUnauthorized || !ok || p["realm"] != AuthRealm || p["algorithm"] != "SHA-256" || p["qop"] != "auth" || p["nonce"] == "" {
			return nil, errors.New("expected Linkz login challenge, check -config and -port")
		}
		nonce, cnonce := p["nonce"], rand.Text()
		keys, err := digestKeys(c.user, c.password)
		if err != nil {
			return nil, fmt.Errorf("read login hash: %w", err)
		}
		ha1 := keys["SHA-256"]
		ha2 := hexHash(sha256.New, method+":"+path)
		response := hexHash(sha256.New, ha1+":"+nonce+":00000001:"+cnonce+":auth:"+ha2)
		req.Header.Set("Authorization", fmt.Sprintf(`Digest username=%q, realm=%q, nonce=%q, uri=%q, algorithm=SHA-256, qop=auth, nc=00000001, cnonce=%q, response=%q`, c.user, AuthRealm, nonce, path, cnonce, response))
	}
	return c.client.Do(req)
}

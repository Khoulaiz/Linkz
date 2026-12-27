package server

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"
)

const latestURL = "https://api.github.com/repos/Khoulaiz/Linkz/releases/latest"

func releaseClient() *http.Client {
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || req.URL.Scheme != "https" || req.URL.Host != "release-assets.githubusercontent.com" {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}
}

func releaseData(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download release: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read download: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, errors.New("release download exceeds size limit")
	}
	return data, nil
}

type githubRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct{ Name, Digest string }
}

func latestRelease(ctx context.Context, client *http.Client) (*githubRelease, error) {
	meta, err := releaseData(ctx, client, latestURL, 1<<20)
	if err != nil {
		return nil, err
	}
	var release githubRelease
	if err := json.Unmarshal(meta, &release); err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}
	if release.Draft || release.Prerelease || release.Tag == "" || semver.Canonical(release.Tag) != release.Tag || semver.Prerelease(release.Tag) != "" {
		return nil, errors.New("expected a stable GitHub release")
	}
	return &release, nil
}

func versionTag(version string) string {
	build, _, _ := strings.Cut(version, " ")
	return "v" + strings.TrimPrefix(build, "v")
}

// The browser or CLI confirms a tag. Only GitHub supplies the version and digest,
// and the running server selects the platform and download URL.
func releaseArchive(ctx context.Context, client *http.Client, version, tag, archive string) ([]byte, error) {
	current := versionTag(version)
	if !semver.IsValid(current) || tag == "" || semver.Canonical(tag) != tag ||
		semver.Prerelease(tag) != "" || semver.Compare(tag, current) <= 0 {
		return nil, errors.New("expected a newer stable release")
	}
	release, err := latestRelease(ctx, client)
	if err != nil {
		return nil, err
	}
	if release.Tag != tag {
		return nil, errors.New("release is no longer the latest stable version")
	}
	for _, asset := range release.Assets {
		if asset.Name != archive || asset.Digest == "" {
			continue
		}
		data, err := releaseData(ctx, client, "https://github.com/Khoulaiz/Linkz/releases/download/"+tag+"/"+archive, 32<<20)
		if err != nil {
			return nil, err
		}
		if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != asset.Digest {
			return nil, errors.New("release SHA-256 mismatch")
		}
		return data, nil
	}
	return nil, errors.New("missing release archive or digest")
}

// Only copy the root executable. Never extract paths or links from the archive.
func unpackExecutable(data []byte, windows bool, dst io.Writer) error {
	const limit = 64 << 20
	var src io.Reader
	if windows {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fmt.Errorf("open zip: %w", err)
		}
		for _, file := range z.File {
			if file.Name == "Linkz.exe" && file.Mode().IsRegular() {
				r, err := file.Open()
				if err != nil {
					return fmt.Errorf("open Linkz.exe: %w", err)
				}
				defer r.Close()
				src = r
				break
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("open gzip: %w", err)
		}
		defer gz.Close()
		tr := tar.NewReader(io.LimitReader(gz, limit+1))
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("read tar: %w", err)
			}
			if h.Name == "Linkz" && h.Typeflag == tar.TypeReg {
				src = tr
				break
			}
		}
	}
	if src == nil {
		return errors.New("missing Linkz executable")
	}
	n, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return fmt.Errorf("unpack Linkz: %w", err)
	}
	if n == 0 || n > limit {
		return errors.New("invalid Linkz executable size")
	}
	return nil
}

func installRelease(ctx context.Context, client *http.Client, exe string, current os.FileInfo, version, tag, archive string) error {
	data, err := releaseArchive(ctx, client, version, tag, archive)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".linkz-update-*.exe")
	if err != nil {
		return fmt.Errorf("stage update: %w", err)
	}
	path := tmp.Name()
	defer os.Remove(path)
	err = unpackExecutable(data, runtime.GOOS == "windows", tmp)
	if err == nil {
		err = tmp.Chmod(current.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err := errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("stage executable: %w", err)
	}
	out, err := exec.CommandContext(ctx, path, "-version").Output()
	if err != nil {
		return fmt.Errorf("test new Linkz: %w", err)
	}
	build, _, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	if "v"+build != tag {
		return errors.New("unexpected Linkz build version")
	}
	now, err := os.Lstat(exe)
	if err != nil {
		return fmt.Errorf("check installed Linkz: %w", err)
	}
	if !os.SameFile(current, now) {
		return errors.New("installed Linkz changed during update")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Windows permits renaming a running executable, but not replacing it.
	if runtime.GOOS == "windows" {
		if err := os.Rename(exe, path+".previous"); err != nil {
			return fmt.Errorf("move running Linkz: %w", err)
		}
	}
	if err := os.Rename(path, exe); err != nil {
		if runtime.GOOS == "windows" {
			err = errors.Join(err, os.Rename(path+".previous", exe))
		}
		return fmt.Errorf("replace Linkz: %w", err)
	}
	return nil
}

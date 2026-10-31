// Package agent downloads buildkite-agent release binaries from GitHub.
package agent

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
)

type Client struct {
	HTTP         *http.Client
	APIBase      string // https://api.github.com
	DownloadBase string // https://github.com/buildkite/agent/releases/download
}

func DefaultClient() Client {
	return Client{
		HTTP:         http.DefaultClient,
		APIBase:      "https://api.github.com",
		DownloadBase: "https://github.com/buildkite/agent/releases/download",
	}
}

var versionRE = regexp.MustCompile(`version (\d+\.\d+\.\d+)`)

// ParseVersion extracts x.y.z from `buildkite-agent --version` output.
func ParseVersion(out string) (string, error) {
	m := versionRE.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("can't parse version from %q", strings.TrimSpace(out))
	}
	return m[1], nil
}

// CompareVersions compares two X.Y.Z versions numerically, returning -1, 0 or 1.
func CompareVersions(a, b string) (int, error) {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		na, err := versionPart(pa, i, a)
		if err != nil {
			return 0, err
		}
		nb, err := versionPart(pb, i, b)
		if err != nil {
			return 0, err
		}
		if na != nb {
			if na < nb {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

func versionPart(parts []string, i int, v string) (int, error) {
	if i >= len(parts) {
		return 0, nil
	}
	n, err := strconv.Atoi(parts[i])
	if err != nil {
		return 0, fmt.Errorf("can't compare version %q", v)
	}
	return n, nil
}

// ChecksumFor finds the sha256 for file in a SHA256SUMS listing.
func ChecksumFor(sums []byte, file string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && f[1] == file {
			return f[0], nil
		}
	}
	return "", fmt.Errorf("no checksum for %s", file)
}

func (c Client) LatestVersion(ctx context.Context) (string, error) {
	body, err := c.get(ctx, c.APIBase+"/repos/buildkite/agent/releases/latest")
	if err != nil {
		return "", err
	}
	var rel struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", fmt.Errorf("parse latest release: %w", err)
	}
	if rel.TagName == "" {
		return "", errors.New("latest release has no tag")
	}
	return strings.TrimPrefix(rel.TagName, "v"), nil
}

// FetchBinary downloads the release archive for goos/goarch (a .zip on Windows,
// a .tar.gz elsewhere), checks it against the release's SHA256SUMS and returns
// the buildkite-agent binary inside it.
func (c Client) FetchBinary(ctx context.Context, version, goos, goarch string) ([]byte, error) {
	base := fmt.Sprintf("%s/v%s", c.DownloadBase, version)
	ext, bin := "tar.gz", "buildkite-agent"
	if goos == "windows" {
		ext, bin = "zip", "buildkite-agent.exe"
	}
	file := fmt.Sprintf("buildkite-agent-%s-%s-%s.%s", goos, goarch, version, ext)

	sums, err := c.get(ctx, fmt.Sprintf("%s/buildkite-agent-%s.SHA256SUMS", base, version))
	if err != nil {
		return nil, err
	}
	want, err := ChecksumFor(sums, file)
	if err != nil {
		return nil, err
	}
	archive, err := c.get(ctx, base+"/"+file)
	if err != nil {
		return nil, err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(archive)); got != want {
		return nil, fmt.Errorf("%s: checksum mismatch: got %s, want %s", file, got, want)
	}
	if ext == "zip" {
		return extractZip(archive, bin)
	}
	return extractTarGz(archive, bin)
}

func extractZip(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if path.Clean(f.Name) != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, fmt.Errorf("%s not found in archive", name)
}

func extractTarGz(tgz []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in archive", name)
		}
		if err != nil {
			return nil, err
		}
		if path.Clean(h.Name) == name {
			return io.ReadAll(tr)
		}
	}
}

func (c Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

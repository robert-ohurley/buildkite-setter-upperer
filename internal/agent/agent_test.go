package agent

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseVersion(t *testing.T) {
	got, err := ParseVersion("buildkite-agent version 4.9.0+15270.735f98f3de\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != "4.9.0" {
		t.Fatalf("got %q", got)
	}
	if _, err := ParseVersion("garbage"); err == nil {
		t.Fatal("expected error")
	}
}

func TestChecksumFor(t *testing.T) {
	sums := []byte("aaa  buildkite-agent-darwin-arm64-4.9.0.tar.gz\nbbb  buildkite-agent-linux-amd64-4.9.0.tar.gz\n")
	got, err := ChecksumFor(sums, "buildkite-agent-linux-amd64-4.9.0.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if got != "bbb" {
		t.Fatalf("got %q", got)
	}
	if _, err := ChecksumFor(sums, "missing.tar.gz"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func tarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func releaseServer(t *testing.T, tgz []byte, sum string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/buildkite/agent/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v4.9.0"}`)
	})
	mux.HandleFunc("/download/v4.9.0/buildkite-agent-linux-amd64-4.9.0.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		w.Write(tgz)
	})
	mux.HandleFunc("/download/v4.9.0/buildkite-agent-windows-amd64-4.9.0.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write(tgz)
	})
	mux.HandleFunc("/download/v4.9.0/buildkite-agent-4.9.0.SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  buildkite-agent-linux-amd64-4.9.0.tar.gz\n", sum)
		fmt.Fprintf(w, "%s  buildkite-agent-windows-amd64-4.9.0.zip\n", sum)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestLatestVersion(t *testing.T) {
	srv := releaseServer(t, nil, "")
	c := Client{HTTP: srv.Client(), APIBase: srv.URL, DownloadBase: srv.URL + "/download"}
	got, err := c.LatestVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != "4.9.0" {
		t.Fatalf("got %q", got)
	}
}

func TestFetchBinaryVerifiesAndExtracts(t *testing.T) {
	tgz := tarball(t, map[string]string{"./buildkite-agent": "BINARY", "./buildkite-agent.cfg": "cfg"})
	srv := releaseServer(t, tgz, fmt.Sprintf("%x", sha256.Sum256(tgz)))
	c := Client{HTTP: srv.Client(), APIBase: srv.URL, DownloadBase: srv.URL + "/download"}

	got, err := c.FetchBinary(context.Background(), "4.9.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "BINARY" {
		t.Fatalf("got %q", got)
	}
}

func TestFetchBinaryRejectsChecksumMismatch(t *testing.T) {
	tgz := tarball(t, map[string]string{"./buildkite-agent": "BINARY"})
	srv := releaseServer(t, tgz, "0000")
	c := Client{HTTP: srv.Client(), APIBase: srv.URL, DownloadBase: srv.URL + "/download"}

	if _, err := c.FetchBinary(context.Background(), "4.9.0", "linux", "amd64"); err == nil {
		t.Fatal("expected checksum error")
	}
}

func TestFetchBinaryWindowsZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("buildkite-agent.exe")
	f.Write([]byte("EXE"))
	zw.Close()
	z := buf.Bytes()
	srv := releaseServer(t, z, fmt.Sprintf("%x", sha256.Sum256(z)))
	c := Client{HTTP: srv.Client(), APIBase: srv.URL, DownloadBase: srv.URL + "/download"}

	got, err := c.FetchBinary(context.Background(), "4.9.0", "windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "EXE" {
		t.Fatalf("got %q", got)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"4.9.0", "4.9.0", 0},
		{"3.100.0", "4.9.0", -1},
		{"4.10.0", "4.9.0", 1},
		{"4.9.1", "4.9.0", 1},
	}
	for _, c := range cases {
		got, err := CompareVersions(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := CompareVersions("4.9.0-beta.1", "4.9.0"); err == nil {
		t.Error("expected error for non-numeric version")
	}
}

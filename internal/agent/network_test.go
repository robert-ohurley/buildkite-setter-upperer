package agent

import (
	"context"
	"os"
	"runtime"
	"testing"
)

// Hits GitHub for real. Run with BKSETUP_NETWORK=1.
func TestFetchLatestFromGitHub(t *testing.T) {
	if os.Getenv("BKSETUP_NETWORK") == "" {
		t.Skip("set BKSETUP_NETWORK=1 to run")
	}
	c := DefaultClient()
	v, err := c.LatestVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	bin, err := c.FetchBinary(context.Background(), v, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	if len(bin) < 1<<20 {
		t.Fatalf("binary for %s is only %d bytes", v, len(bin))
	}
}

package updater

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.zip")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksum(context.Background(), path, ""); err == nil {
		t.Fatal("accepted missing checksum")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  release.zip")
	}))
	defer srv.Close()
	if err := verifyChecksum(context.Background(), path, srv.URL); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksum(context.Background(), path, srv.URL); err == nil {
		t.Fatal("accepted mismatched checksum")
	}
}

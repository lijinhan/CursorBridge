package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestIncrementalDownload(t *testing.T) {
	dir := t.TempDir()
	prior := filepath.Join(dir, "prior")
	dest := filepath.Join(dir, "new")
	shared := bytes.Repeat([]byte("a"), blockSize)
	if err := os.WriteFile(prior, shared, 0600); err != nil {
		t.Fatal(err)
	}
	updated := append(shared, []byte("changed")...)
	hashes := []string{fmt.Sprintf("%x", sha256.Sum256(shared)), fmt.Sprintf("%x", sha256.Sum256(updated[blockSize:]))}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index" {
			json.NewEncoder(w).Encode(hashes)
			return
		}
		if r.Header.Get("Range") != "bytes=1048576-1048582" {
			t.Error("expected seven-byte range")
		}
		http.ServeContent(w, r, "release.zip", time.Time{}, bytes.NewReader(updated))
	}))
	defer srv.Close()
	info := UpdateInfo{DownloadURL: srv.URL, BlocksURL: srv.URL + "/index", FileSize: int64(len(updated))}
	if err := assemble(context.Background(), info, prior, dest, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, updated) {
		t.Fatal("reconstruction failed", err)
	}
}
func TestReplacementRollback(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "old app")
	src := filepath.Join(dir, "replacement")
	if err := os.WriteFile(target, []byte("first"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("second"), 0700); err != nil {
		t.Fatal(err)
	}
	err := replaceAndLaunch(target, src, func() error { return errors.New("launch failed") })
	b, e := os.ReadFile(target)
	if err == nil || e != nil || string(b) != "first" {
		t.Fatalf("rollback: %v %v %q", err, e, b)
	}
}
func TestReplacementLaunch(t *testing.T) {
	if os.Getenv("CURSORBRIDGE_TEST_CHILD") == "1" {
		fmt.Println("replacement started")
		return
	}
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "test replacement.exe")
	if err = os.WriteFile(target, []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	err = replaceAndLaunch(target, src, func() error {
		cmd := exec.Command(target, "-test.run=^TestReplacementLaunch$")
		cmd.Env = append(os.Environ(), "CURSORBRIDGE_TEST_CHILD=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("replacement started")) {
			return fmt.Errorf("launch: %v, %s", err, out)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Exercise replacement of an executable while it is running. Only a temporary
// copy of this test program is replaced, never the original test binary.
func TestRunningReplacement(t *testing.T) {
	if replacement := os.Getenv("CURSORBRIDGE_TEST_REPLACEMENT"); replacement != "" {
		target, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		err = replaceAndLaunch(target, replacement, func() error {
			cmd := exec.Command(target, "-test.run=^TestReplacementLaunch$")
			cmd.Env = append(os.Environ(), "CURSORBRIDGE_TEST_CHILD=1")
			b, err := cmd.CombinedOutput()
			if err != nil || !bytes.Contains(b, []byte("replacement started")) {
				return fmt.Errorf("unexpected output %q: %v", b, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "app.exe")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(target, b, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(target, "-test.run=^TestRunningReplacement$")
	cmd.Env = append(os.Environ(), "CURSORBRIDGE_TEST_REPLACEMENT="+src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}

package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Use the same archive layouts that the three release jobs publish.
func TestDownloadAndPrepare(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	filename := assetName("2.0.0")
	const contents = "sample release"
	var archive bytes.Buffer
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.HasSuffix(filename, ".zip") {
		w := zip.NewWriter(&archive)
		entry := "CursorBridge.exe"
		if runtime.GOOS == "darwin" {
			entry = "CursorBridge.app/Contents/MacOS/CursorBridge"
		}
		file, err := w.Create(entry)
		must(err)
		_, err = io.WriteString(file, contents)
		must(err)
		must(w.Close())
	} else {
		gzipWriter := gzip.NewWriter(&archive)
		w := tar.NewWriter(gzipWriter)
		must(w.WriteHeader(&tar.Header{Name: "CursorBridge", Mode: 0755, Size: int64(len(contents))}))
		_, err := io.WriteString(w, contents)
		must(err)
		must(w.Close())
		must(gzipWriter.Close())
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/archive":
			w.Write(archive.Bytes())
		case "/sum":
			fmt.Fprintf(w, "%x  %s", sha256.Sum256(archive.Bytes()), filename)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	info := UpdateInfo{CurrentTag: "v1.0.0", Filename: filename, DownloadURL: srv.URL + "/archive", SHA256URL: srv.URL + "/sum", FileSize: int64(archive.Len())}
	percent := 0
	path, err := Download(context.Background(), info, func(p DownloadProgress) { percent = p.Percent })
	must(err)
	if percent != 100 {
		t.Fatalf("progress %d", percent)
	}
	replacement, err := PrepareInstall(path, info.SHA256URL)
	must(err)
	if runtime.GOOS == "darwin" {
		replacement = filepath.Join(replacement, "Contents", "MacOS", "CursorBridge")
	}
	data, err := os.ReadFile(replacement)
	must(err)
	if string(data) != contents {
		t.Fatal("archive content mismatch")
	}
	must(os.WriteFile(path, []byte("modified"), 0600))
	if _, err := PrepareInstall(path, info.SHA256URL); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum rejection before extraction, got %v", err)
	}
}

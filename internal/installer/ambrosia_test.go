package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestEnsureAmbrosiaDownloadsVerifiesAndExtracts(t *testing.T) {
	wantBin := []byte("ambrosia-arm64-firmware-bytes")
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, err := zw.Create("ambrosia-" + AmbrosiaVersion + "/ambrosia.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(wantBin); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := zipBuf.Bytes()
	wantZipHash := sha256Hex(zipBytes)
	wantBinHash := sha256Hex(wantBin)

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	xdg := t.TempDir()
	path, err := ensureAmbrosiaFrom(context.Background(), xdg, srv.URL+"/ambrosia.zip", wantZipHash, wantBinHash, srv.Client(), nil)
	if err != nil {
		t.Fatalf("ensureAmbrosiaFrom: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(wantBin) {
		t.Fatalf("extracted ambrosia mismatch: got %q, want %q", got, wantBin)
	}
	if hits != 1 {
		t.Fatalf("expected 1 download hit, got %d", hits)
	}

	// Second call must reuse cached verified file without HTTP request.
	if _, err := ensureAmbrosiaFrom(context.Background(), xdg, srv.URL+"/ambrosia.zip", wantZipHash, wantBinHash, srv.Client(), nil); err != nil {
		t.Fatalf("second ensureAmbrosiaFrom: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected cached hit without redownload, got %d hits", hits)
	}
}

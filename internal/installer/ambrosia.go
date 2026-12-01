package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Upstream Ambrosia firmware pin (steelbrain/reims-vgpu 3731afd
// crates/reims-ctl/src/ambrosia.rs:25-42).
const (
	AmbrosiaVersion     = "0.1.3"
	AmbrosiaZipURL      = "https://github.com/steelbrain/ambrosia/releases/download/v0.1.3/ambrosia-0.1.3.zip"
	AmbrosiaZipSHA256   = "72e5d354e295e86652b7bdd799b389625aa6e3fdbf704fd43cf4d2dd4865ef55"
	AmbrosiaImageSHA256 = "617ac54c841c8f2a7342ae064d58c9b9f306fba89760dabb39cd1b8ce775985b"
)

// AmbrosiaPath returns where reims-ctl expects the extracted Ambrosia firmware
// binary: <XDG_DATA_HOME>/reims-ctl/ambrosia/ambrosia-0.1.3.bin.
func AmbrosiaPath(xdgDataDir string) string {
	return filepath.Join(xdgDataDir, "reims-ctl", "ambrosia", "ambrosia-"+AmbrosiaVersion+".bin")
}

// EnsureAmbrosia guarantees that Ambrosia firmware is downloaded (via reims-go's
// system-proxy-aware HTTP client), verified against both zip and binary SHA-256,
// and stored where reims-ctl expects it.
func EnsureAmbrosia(ctx context.Context, xdgDataDir string, client *http.Client, onUpdate func(Update)) (string, error) {
	return ensureAmbrosiaFrom(ctx, xdgDataDir, AmbrosiaZipURL, AmbrosiaZipSHA256, AmbrosiaImageSHA256, client, onUpdate)
}

func ensureAmbrosiaFrom(ctx context.Context, xdgDataDir, zipURL, wantZipHash, wantBinHash string, client *http.Client, onUpdate func(Update)) (string, error) {
	if strings.TrimSpace(xdgDataDir) == "" {
		return "", nil
	}
	dest := AmbrosiaPath(xdgDataDir)
	if ok, _ := fileMatchesSHA256(dest, wantBinHash); ok {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if client == nil {
		client = newIdleHTTPClient(60 * time.Second)
	}
	step := fmt.Sprintf("downloading Ambrosia %s ARM64 boot firmware", AmbrosiaVersion)
	if onUpdate != nil {
		onUpdate(Update{Kind: KindStep, Step: step, Message: step, Percent: -1})
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, zipURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "reims-go")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download Ambrosia %s: %w", AmbrosiaVersion, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download Ambrosia %s: HTTP %d", AmbrosiaVersion, resp.StatusCode)
	}
	const maxZipBytes = 16 << 20
	zipBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxZipBytes+1))
	if err != nil {
		return "", fmt.Errorf("read Ambrosia %s zip: %w", AmbrosiaVersion, err)
	}
	if len(zipBytes) > maxZipBytes {
		return "", fmt.Errorf("Ambrosia zip exceeds %d bytes", maxZipBytes)
	}

	gotZipHash := sha256Hex(zipBytes)
	if !strings.EqualFold(gotZipHash, wantZipHash) {
		return "", fmt.Errorf("Ambrosia zip SHA-256 mismatch: got %s, want %s", gotZipHash, wantZipHash)
	}

	binBytes, err := extractAmbrosiaBin(zipBytes)
	if err != nil {
		return "", err
	}
	gotBinHash := sha256Hex(binBytes)
	if !strings.EqualFold(gotBinHash, wantBinHash) {
		return "", fmt.Errorf("ambrosia.bin SHA-256 mismatch: got %s, want %s", gotBinHash, wantBinHash)
	}

	part := dest + ".part"
	if err := os.WriteFile(part, binBytes, 0o644); err != nil {
		return "", err
	}
	_ = os.Remove(dest)
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	return dest, nil
}

func extractAmbrosiaBin(zipBytes []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("open Ambrosia zip: %w", err)
	}
	wantExact := "ambrosia-" + AmbrosiaVersion + "/ambrosia.bin"
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == wantExact || name == "ambrosia.bin" || strings.HasSuffix(name, "/ambrosia.bin") {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 16<<20))
		}
	}
	return nil, fmt.Errorf("Ambrosia zip missing %s", wantExact)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

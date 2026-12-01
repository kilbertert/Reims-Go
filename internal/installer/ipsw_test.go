package installer

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseIPSWCatalogResolvesSHA1FromPhysicalMac(t *testing.T) {
	const sample = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>MobileDeviceSoftwareVersionsByVersion</key>
  <dict>
    <key>1</key>
    <dict>
      <key>MobileDeviceSoftwareVersions</key>
      <dict>
        <key>Mac16,1</key>
        <dict>
          <key>26B131</key>
          <dict>
            <key>Restore</key>
            <dict>
              <key>BuildVersion</key><string>26B131</string>
              <key>ProductVersion</key><string>27.2.1</string>
              <key>FirmwareURL</key><string>https://updates.cdn-apple.com/test/UniversalMac_27.2.1_26B131_Restore.ipsw</string>
              <key>FirmwareSHA1</key><string>AABBCCDDEEFF00112233445566778899AABBCCDD</string>
            </dict>
          </dict>
        </dict>
        <key>VirtualMac2,1</key>
        <dict>
          <key>26B131</key>
          <dict>
            <key>Restore</key>
            <dict>
              <key>BuildVersion</key><string>26B131</string>
              <key>ProductVersion</key><string>27.2.1</string>
              <key>FirmwareURL</key><string>https://updates.cdn-apple.com/test/UniversalMac_27.2.1_26B131_Restore.ipsw</string>
            </dict>
          </dict>
          <key>25G342</key>
          <dict>
            <key>Restore</key>
            <dict>
              <key>BuildVersion</key><string>25G342</string>
              <key>ProductVersion</key><string>26.7.3</string>
              <key>FirmwareURL</key><string>https://updates.cdn-apple.com/test/UniversalMac_26.7.3_25G342_Restore.ipsw</string>
            </dict>
          </dict>
        </dict>
      </dict>
    </dict>
  </dict>
</dict>
</plist>`

	entries, err := ParseIPSWCatalog([]byte(sample))
	if err != nil {
		t.Fatalf("ParseIPSWCatalog: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].Version != "27.2.1" || entries[0].Build != "26B131" {
		t.Fatalf("expected newest 27.2.1 (26B131) first, got %+v", entries[0])
	}
	if entries[0].SHA1 != "aabbccddeeff00112233445566778899aabbccdd" {
		t.Fatalf("expected SHA1 resolved from physical Mac entry, got %q", entries[0].SHA1)
	}
	if entries[0].FileName() != "UniversalMac_27.2.1_26B131_Restore.ipsw" {
		t.Fatalf("unexpected FileName: %q", entries[0].FileName())
	}
	if entries[0].Title() != "macOS 27" {
		t.Fatalf("unexpected Title: %q", entries[0].Title())
	}
}

func TestDownloadIPSWResumesAndVerifiesSHA1(t *testing.T) {
	payload := []byte("0123456789abcdef-apple-ipsw-test-payload")
	sum := sha1.Sum(payload)
	wantSHA1 := hex.EncodeToString(sum[:])

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.xml":
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>MobileDeviceSoftwareVersionsByVersion</key>
  <dict><key>1</key><dict><key>MobileDeviceSoftwareVersions</key><dict>
    <key>Mac16,1</key><dict><key>26B131</key><dict><key>Restore</key><dict>
      <key>BuildVersion</key><string>26B131</string>
      <key>ProductVersion</key><string>27.2.1</string>
      <key>FirmwareURL</key><string>%s/UniversalMac_27.2.1_26B131_Restore.ipsw</string>
      <key>FirmwareSHA1</key><string>%s</string>
    </dict></dict></dict>
    <key>VirtualMac2,1</key><dict><key>26B131</key><dict><key>Restore</key><dict>
      <key>BuildVersion</key><string>26B131</string>
      <key>ProductVersion</key><string>27.2.1</string>
      <key>FirmwareURL</key><string>%s/UniversalMac_27.2.1_26B131_Restore.ipsw</string>
    </dict></dict></dict>
  </dict></dict></dict>
</dict></plist>`, srvURL, wantSHA1, srvURL)
		case "/UniversalMac_27.2.1_26B131_Restore.ipsw":
			rng := r.Header.Get("Range")
			if strings.HasPrefix(rng, "bytes=") {
				parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
				start, _ := strconv.Atoi(parts[0])
				end := len(payload) - 1
				if len(parts) > 1 && parts[1] != "" {
					end, _ = strconv.Atoi(parts[1])
				}
				if start >= len(payload) {
					w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
					return
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(payload[start : end+1])
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	dir := t.TempDir()
	// Pre-seed a partial download of the first 10 bytes to verify Range resume.
	part := filepath.Join(dir, "UniversalMac_27.2.1_26B131_Restore.ipsw.part")
	if err := os.WriteFile(part, payload[:10], 0o644); err != nil {
		t.Fatal(err)
	}

	c := &Client{InstallersDir: dir}
	rels, err := c.listIPSWFrom(context.Background(), srv.Client(), srv.URL+"/catalog.xml", nil)
	if err != nil {
		t.Fatalf("listIPSWFrom: %v", err)
	}
	if len(rels) != 1 || rels[0].Size != int64(len(payload)) {
		t.Fatalf("unexpected releases: %+v", rels)
	}

	res, err := c.downloadIPSWFrom(context.Background(), srv.Client(), srv.URL+"/catalog.xml", "latest", nil)
	if err != nil {
		t.Fatalf("downloadIPSWFrom: %v", err)
	}
	if res.Version != "27.2.1" || res.Build != "26B131" {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, err := os.ReadFile(res.Image)
	if err != nil {
		t.Fatalf("read final ipsw: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("resumed payload mismatch: got %q, want %q", got, payload)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatalf("expected .part removed after completion")
	}
}

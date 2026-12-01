package installer

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AppleIPSWCatalogURL is Apple's official macOS IPSW catalog read by
// Virtualization.framework and upstream reims-restore (catalog.rs:20-25).
const (
	AppleIPSWCatalogURL = "https://mesu.apple.com/assets/macos/com_apple_macOSIPSW/com_apple_macOSIPSW.xml"
	AppleVirtualMacID   = "VirtualMac2,1"
)

// IPSWEntry describes one VirtualMac2,1 macOS IPSW entry from Apple's catalog.
type IPSWEntry struct {
	Version string `json:"version"`
	Build   string `json:"build"`
	URL     string `json:"url"`
	SHA1    string `json:"sha1,omitempty"`
	Size    int64  `json:"size,omitempty"`
}

// FileName returns Apple's own IPSW filename (last segment of URL).
func (e IPSWEntry) FileName() string {
	idx := strings.LastIndex(e.URL, "/")
	if idx >= 0 && idx+1 < len(e.URL) {
		return e.URL[idx+1:]
	}
	return fmt.Sprintf("UniversalMac_%s_%s_Restore.ipsw", e.Version, e.Build)
}

// Title returns the marketing name for the entry's macOS major version.
func (e IPSWEntry) Title() string {
	major := strings.Split(strings.TrimSpace(e.Version), ".")[0]
	switch major {
	case "27":
		return "macOS 27"
	case "26":
		return "macOS Tahoe"
	case "15":
		return "macOS Sequoia"
	case "14":
		return "macOS Sonoma"
	default:
		if major != "" {
			return "macOS " + major
		}
		return "macOS"
	}
}

// ToRelease converts an IPSWEntry into the shared Release DTO used by CLI/UI.
func (e IPSWEntry) ToRelease() Release {
	return Release{
		Product: "ipsw:" + e.Build,
		Title:   e.Title(),
		Version: e.Version,
		Build:   e.Build,
		Size:    e.Size,
	}
}

// ParseIPSWCatalog parses Apple's XML plist catalog (com_apple_macOSIPSW.xml)
// and extracts VirtualMac2,1 restore entries, resolving missing VirtualMac2,1
// SHA-1 digests from physical Mac entries sharing the same FirmwareURL
// (matching upstream crates/reims-restore/src/catalog.rs:47-105).
func ParseIPSWCatalog(xmlBytes []byte) ([]IPSWEntry, error) {
	root, err := parseXMLPlist(xmlBytes)
	if err != nil {
		return nil, fmt.Errorf("parse Apple IPSW plist: %w", err)
	}
	rootDict, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("Apple IPSW catalog root is not a dictionary")
	}

	digests := map[string]string{}
	collectIPSWDigests(rootDict, digests)

	byVer, ok := rootDict["MobileDeviceSoftwareVersionsByVersion"].(map[string]any)
	if !ok {
		return nil, errors.New("Apple IPSW catalog missing MobileDeviceSoftwareVersionsByVersion")
	}

	seen := map[string]bool{}
	var out []IPSWEntry
	for _, v := range byVer {
		vm, ok := v.(map[string]any)
		if !ok {
			continue
		}
		devs, ok := vm["MobileDeviceSoftwareVersions"].(map[string]any)
		if !ok {
			continue
		}
		builds, ok := devs[AppleVirtualMacID].(map[string]any)
		if !ok {
			continue
		}
		for _, b := range builds {
			bm, ok := b.(map[string]any)
			if !ok {
				continue
			}
			restore, ok := bm["Restore"].(map[string]any)
			if !ok {
				continue
			}
			ver, _ := restore["ProductVersion"].(string)
			build, _ := restore["BuildVersion"].(string)
			rawURL, _ := restore["FirmwareURL"].(string)
			ver = strings.TrimSpace(ver)
			build = strings.TrimSpace(build)
			rawURL = strings.TrimSpace(rawURL)
			if ver == "" || build == "" || rawURL == "" {
				continue
			}
			shaHex, _ := restore["FirmwareSHA1"].(string)
			shaHex = strings.ToLower(strings.TrimSpace(shaHex))
			if shaHex == "" {
				shaHex = digests[rawURL]
			}
			key := ver + "|" + build + "|" + rawURL
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, IPSWEntry{
				Version: ver,
				Build:   build,
				URL:     rawURL,
				SHA1:    shaHex,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if c := compareVersionParts(out[i].Version, out[j].Version); c != 0 {
			return c > 0
		}
		return out[i].Build > out[j].Build
	})
	return out, nil
}

func collectIPSWDigests(v any, out map[string]string) {
	switch cur := v.(type) {
	case map[string]any:
		u, _ := cur["FirmwareURL"].(string)
		s, _ := cur["FirmwareSHA1"].(string)
		u = strings.TrimSpace(u)
		s = strings.ToLower(strings.TrimSpace(s))
		if u != "" && s != "" {
			out[u] = s
		}
		for _, child := range cur {
			collectIPSWDigests(child, out)
		}
	case []any:
		for _, item := range cur {
			collectIPSWDigests(item, out)
		}
	}
}

func compareVersionParts(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
	}
	return 0
}

// FetchIPSWCatalog downloads and parses Apple's VirtualMac2,1 IPSW catalog.
func FetchIPSWCatalog(ctx context.Context, client *http.Client, catalogURL string) ([]IPSWEntry, error) {
	if strings.TrimSpace(catalogURL) == "" {
		catalogURL = AppleIPSWCatalogURL
	}
	if client == nil {
		client = newIdleHTTPClient(30 * time.Second)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, catalogURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "reims-go")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch Apple IPSW catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Apple IPSW catalog answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("read Apple IPSW catalog: %w", err)
	}
	entries, err := ParseIPSWCatalog(body)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("Apple IPSW catalog lists no entries for %s", AppleVirtualMacID)
	}
	return entries, nil
}

// probeContentSize queries the byte length of rawURL using Range: bytes=0-0
// (falling back to HEAD) with a short timeout; returns 0 if unavailable.
func probeContentSize(ctx context.Context, client *http.Client, rawURL string) int64 {
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("User-Agent", "reims-go")
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if idx := strings.LastIndex(cr, "/"); idx >= 0 {
			if n, err := strconv.ParseInt(strings.TrimSpace(cr[idx+1:]), 10, 64); err == nil && n > 0 {
				return n
			}
		}
	}
	if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		return resp.ContentLength
	}
	return 0
}

// ListIPSW lists the Apple Silicon macOS IPSW releases Apple currently offers
// for VirtualMac2,1, newest first.
func (c *Client) ListIPSW(ctx context.Context, onUpdate func(Update)) ([]Release, error) {
	return c.listIPSWFrom(ctx, nil, AppleIPSWCatalogURL, onUpdate)
}

func (c *Client) listIPSWFrom(ctx context.Context, httpClient *http.Client, catalogURL string, onUpdate func(Update)) ([]Release, error) {
	if onUpdate != nil {
		onUpdate(Update{Kind: KindStep, Message: "fetching Apple IPSW catalog", Step: "fetching Apple IPSW catalog", Percent: -1})
	}
	if httpClient == nil {
		httpClient = newIdleHTTPClient(30 * time.Second)
	}
	entries, err := FetchIPSWCatalog(ctx, httpClient, catalogURL)
	if err != nil {
		return nil, err
	}
	releases := make([]Release, 0, len(entries))
	for i := range entries {
		entries[i].Size = probeContentSize(ctx, httpClient, entries[i].URL)
		releases = append(releases, entries[i].ToRelease())
	}
	return releases, nil
}

// PickIPSWEntry resolves spec ("latest", exact version "27.2.1", major "27",
// or build "26B131") from catalog entries.
func PickIPSWEntry(spec string, entries []IPSWEntry) (IPSWEntry, error) {
	s := strings.TrimSpace(spec)
	if len(entries) == 0 {
		return IPSWEntry{}, errors.New("no IPSW entries available")
	}
	if s == "" || strings.EqualFold(s, "latest") {
		return entries[0], nil
	}
	for _, e := range entries {
		if strings.EqualFold(e.Version, s) || strings.EqualFold(e.Build, s) {
			return e, nil
		}
	}
	// Major version prefix match (e.g. "27" -> "27.2.1").
	for _, e := range entries {
		if strings.HasPrefix(e.Version, s+".") {
			return e, nil
		}
	}
	return IPSWEntry{}, fmt.Errorf("Apple's IPSW catalog does not offer macOS %s (available: %s %s)", s, entries[0].Version, entries[0].Build)
}

// DownloadIPSW downloads (or resumes) an Apple Silicon macOS IPSW into
// c.InstallersDir using system-proxy-aware HTTP with Range resume and SHA-1
// verification, matching upstream reims-restore's filename and lock conventions.
func (c *Client) DownloadIPSW(ctx context.Context, spec string, onUpdate func(Update)) (*Result, error) {
	return c.downloadIPSWFrom(ctx, nil, AppleIPSWCatalogURL, spec, onUpdate)
}

func (c *Client) downloadIPSWFrom(ctx context.Context, httpClient *http.Client, catalogURL, spec string, onUpdate func(Update)) (*Result, error) {
	if onUpdate == nil {
		onUpdate = func(Update) {}
	}
	if httpClient == nil {
		httpClient = newIdleHTTPClient(60 * time.Second)
	}
	if err := os.MkdirAll(c.InstallersDir, 0o755); err != nil {
		return nil, err
	}

	// If spec matches an already-downloaded complete IPSW on disk, reuse it without network.
	if cached, err := c.ListCached(); err == nil && spec != "" && !strings.EqualFold(spec, "latest") {
		for _, item := range cached {
			if item.Kind == "ipsw" && !item.Partial &&
				(strings.EqualFold(item.Version, spec) || strings.EqualFold(item.Build, spec) || strings.HasPrefix(item.Version, spec+".")) {
				return &Result{Image: item.Path, Version: item.Version, Build: item.Build}, nil
			}
		}
	}

	step := "fetching Apple IPSW catalog"
	onUpdate(Update{Kind: KindStep, Step: step, Message: step, Percent: -1})
	entries, err := FetchIPSWCatalog(ctx, httpClient, catalogURL)
	if err != nil {
		return nil, err
	}
	entry, err := PickIPSWEntry(spec, entries)
	if err != nil {
		return nil, err
	}

	fileName := entry.FileName()
	finalPath := filepath.Join(c.InstallersDir, fileName)
	partPath := finalPath + ".part"

	// Hold the same hidden lock file upstream reims-restore uses (.<name>.lock).
	unlockFile, err := c.lockFile(ctx, filepath.Join(c.InstallersDir, "."+fileName+".lock"), onUpdate)
	if err != nil {
		return nil, err
	}
	defer unlockFile()

	// Check if already downloaded cleanly.
	if st, err := os.Stat(finalPath); err == nil && !st.IsDir() {
		if entry.SHA1 == "" {
			return &Result{Image: finalPath, Version: entry.Version, Build: entry.Build}, nil
		}
		verifyStep := "verifying cached IPSW checksum"
		onUpdate(Update{Kind: KindStep, Step: verifyStep, Message: verifyStep, Percent: -1})
		if got, err := fileSHA1(ctx, finalPath); err == nil && strings.EqualFold(got, entry.SHA1) {
			return &Result{Image: finalPath, Version: entry.Version, Build: entry.Build}, nil
		}
	}

	dlStep := fmt.Sprintf("downloading macOS %s (%s) IPSW", entry.Version, entry.Build)
	onUpdate(Update{Kind: KindStep, Step: dlStep, Message: dlStep, Percent: -1})

	for attempt := 0; ; attempt++ {
		var have int64
		if st, err := os.Stat(partPath); err == nil && !st.IsDir() {
			have = st.Size()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "reims-go")
		if have > 0 {
			req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("download %s: %w", fileName, err)
		}

		flags := os.O_CREATE | os.O_WRONLY
		var total int64
		switch resp.StatusCode {
		case http.StatusPartialContent:
			flags |= os.O_APPEND
			if cr := resp.Header.Get("Content-Range"); cr != "" {
				if idx := strings.LastIndex(cr, "/"); idx >= 0 {
					total, _ = strconv.ParseInt(strings.TrimSpace(cr[idx+1:]), 10, 64)
				}
			}
			if total <= 0 && resp.ContentLength > 0 {
				total = have + resp.ContentLength
			}
		case http.StatusOK:
			have = 0
			flags |= os.O_TRUNC
			if resp.ContentLength > 0 {
				total = resp.ContentLength
			}
		case http.StatusRequestedRangeNotSatisfiable:
			resp.Body.Close()
			if attempt > 0 {
				_ = os.Remove(partPath)
				return nil, fmt.Errorf("download %s: HTTP 416", fileName)
			}
			// Part may already be complete; try verifying before discarding.
			if entry.SHA1 != "" {
				if got, err := fileSHA1(ctx, partPath); err == nil && strings.EqualFold(got, entry.SHA1) {
					if err := os.Rename(partPath, finalPath); err != nil {
						return nil, err
					}
					return &Result{Image: finalPath, Version: entry.Version, Build: entry.Build}, nil
				}
			}
			_ = os.Remove(partPath)
			continue
		default:
			resp.Body.Close()
			return nil, fmt.Errorf("download %s: HTTP %d", fileName, resp.StatusCode)
		}

		copyErr := streamToPart(ctx, resp.Body, partPath, flags, have, total, dlStep, onUpdate)
		resp.Body.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		break
	}

	if entry.SHA1 != "" {
		verifyStep := "verifying IPSW SHA-1 checksum"
		onUpdate(Update{Kind: KindStep, Step: verifyStep, Message: verifyStep, Percent: -1})
		got, err := fileSHA1(ctx, partPath)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(got, entry.SHA1) {
			_ = os.Remove(partPath)
			return nil, fmt.Errorf("%s: SHA-1 mismatch (expected %s, got %s); download discarded", fileName, entry.SHA1, got)
		}
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		return nil, err
	}
	return &Result{Image: finalPath, Version: entry.Version, Build: entry.Build}, nil
}

func (c *Client) lockFile(ctx context.Context, path string, onUpdate func(Update)) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	poll := c.LockPoll
	if poll <= 0 {
		poll = time.Second
	}
	said := false
	for {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if ok {
			return func() { unlock(f); f.Close() }, nil
		}
		if !said {
			onUpdate(Update{Kind: KindNote, Message: waitingNote, Percent: -1})
			said = true
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(poll):
		}
	}
}

func streamToPart(ctx context.Context, body io.Reader, partPath string, flags int, have, total int64, step string, onUpdate func(Update)) error {
	f, err := os.OpenFile(partPath, flags, 0o644)
	if err != nil {
		return err
	}
	done := have
	onUpdate(Update{Kind: KindProgress, Step: step, Done: done, Total: total, Percent: percentOf(done, total)})
	buf := make([]byte, 256*1024)
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return err
		}
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return werr
			}
			done += int64(n)
			if time.Since(last) >= 150*time.Millisecond {
				onUpdate(Update{Kind: KindProgress, Step: step, Done: done, Total: total, Percent: percentOf(done, total)})
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	onUpdate(Update{Kind: KindProgress, Step: step, Done: done, Total: total, Percent: percentOf(done, total)})
	return nil
}

func fileSHA1(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ── Lightweight pure-Go Apple XML plist parser ───────────────

func parseXMLPlist(data []byte) (any, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "plist" {
			return decodeNextPlistValue(dec)
		}
	}
}

func decodeNextPlistValue(dec *xml.Decoder) (any, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return decodePlistElement(dec, t)
		case xml.EndElement:
			return nil, io.EOF
		}
	}
}

func decodePlistElement(dec *xml.Decoder, start xml.StartElement) (any, error) {
	switch start.Name.Local {
	case "dict":
		m := make(map[string]any)
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				return m, nil
			case xml.StartElement:
				if t.Name.Local != "key" {
					if _, err := decodePlistElement(dec, t); err != nil {
						return nil, err
					}
					continue
				}
				var key string
				if err := dec.DecodeElement(&key, &t); err != nil {
					return nil, err
				}
				val, err := decodeNextPlistValue(dec)
				if err != nil {
					return nil, err
				}
				m[key] = val
			}
		}
	case "array":
		var arr []any
		for {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				return arr, nil
			case xml.StartElement:
				val, err := decodePlistElement(dec, t)
				if err != nil {
					return nil, err
				}
				arr = append(arr, val)
			}
		}
	case "string", "date", "data", "integer", "real":
		var s string
		if err := dec.DecodeElement(&s, &start); err != nil {
			return nil, err
		}
		return s, nil
	case "true":
		if err := dec.Skip(); err != nil {
			return nil, err
		}
		return true, nil
	case "false":
		if err := dec.Skip(); err != nil {
			return nil, err
		}
		return false, nil
	default:
		if err := dec.Skip(); err != nil {
			return nil, err
		}
		return nil, nil
	}
}

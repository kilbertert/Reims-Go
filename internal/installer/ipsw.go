package installer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Nwflower/reims-go/internal/netproxy"
)

var (
	// Matches `Apple offers macOS 27.2.1 (26B131): https://...`
	reRestoreOffer = regexp.MustCompile(`^Apple offers macOS\s+([^\s(]+)\s+\(([^)]+)\):\s*(\S+)$`)
	// Matches `  macOS 27.2.1 (26B131)  16.5 GB  UniversalMac_27.2.1_26B131_Restore.ipsw`
	reRestoreLocal = regexp.MustCompile(`^\s*macOS\s+([^\s(]+)\s+\(([^)]+)\)\s+(\d+(?:\.\d+)?)\s*(MB|GB)\s+(\S+)$`)
	// Matches `  42% of 16.5 GB` emitted by reims-restore download on stderr.
	reRestorePct = regexp.MustCompile(`^\s*(\d{1,3})%\s+of\s+(\d+(?:\.\d+)?)\s*(MB|GB)$`)
)

// ParseIPSWList parses `reims-restore list` stdout into Release entries and a
// map from "<version>|<build>" to Apple's IPSW download URL for optional HEAD
// Content-Length probing.
func ParseIPSWList(text string) ([]Release, map[string]string) {
	var out []Release
	urls := map[string]string{}
	seen := map[string]int{}

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		if m := reRestoreOffer.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			ver, build, u := m[1], m[2], m[3]
			key := ver + "|" + build
			urls[key] = u
			if _, exists := seen[key]; !exists {
				seen[key] = len(out)
				out = append(out, Release{
					Product: "ipsw-" + build,
					Title:   "macOS " + ver + " (IPSW)",
					Version: ver,
					Build:   build,
				})
			}
			continue
		}
		if m := reRestoreLocal.FindStringSubmatch(line); m != nil {
			ver, build := m[1], m[2]
			sz := sizeBytes(m[3], m[4])
			key := ver + "|" + build
			if idx, exists := seen[key]; exists {
				if out[idx].Size == 0 && sz > 0 {
					out[idx].Size = sz
				}
			} else {
				seen[key] = len(out)
				out = append(out, Release{
					Product: "ipsw-" + build,
					Title:   "macOS " + ver + " (IPSW)",
					Version: ver,
					Build:   build,
					Size:    sz,
				})
			}
		}
	}
	return out, urls
}

// ParseRestoreProgressLine parses one \r- or \n-delimited stderr chunk from
// `reims-restore download`.
func ParseRestoreProgressLine(line string) (Update, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return Update{}, false
	}
	if m := reRestorePct.FindStringSubmatch(trimmed); m != nil {
		pct, _ := strconv.Atoi(m[1])
		if pct > 100 {
			pct = 100
		}
		total := sizeBytes(m[2], m[3])
		return Update{
			Kind:    KindProgress,
			Step:    "downloading IPSW",
			Done:    total * int64(pct) / 100,
			Total:   total,
			Percent: float64(pct),
		}, true
	}
	if strings.HasPrefix(line, "  ") {
		return Update{Kind: KindNote, Message: trimmed, Percent: -1}, true
	}
	return Update{Kind: KindStep, Message: trimmed, Step: trimmed, Percent: -1}, true
}

func scanCRorLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		advance = i + 1
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			advance = i + 2
		}
		return advance, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// ListIPSW runs `reims-restore list --cache <InstallersDir>` and returns the
// IPSW releases offered by Apple and/or cached locally.
func (c *Client) ListIPSW(ctx context.Context, onUpdate func(Update)) ([]Release, error) {
	if strings.TrimSpace(c.Restore) == "" {
		return nil, errors.New("reims-restore binary not configured in active runtime")
	}
	if onUpdate != nil {
		onUpdate(Update{Kind: KindStep, Message: "reading Apple IPSW catalog", Step: "reading Apple IPSW catalog", Percent: -1})
	}
	if err := os.MkdirAll(c.InstallersDir, 0o755); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, c.Restore, "list", "--cache", c.InstallersDir)
	configureCmd(cmd)
	cmd.Env = c.Env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return nil, fmt.Errorf("reims-restore list: %w (%s)", err, msg)
	}
	list, urls := ParseIPSWList(out.String())
	probeIPSWContentLengths(ctx, list, urls)
	return list, nil
}

func probeIPSWContentLengths(ctx context.Context, list []Release, urls map[string]string) {
	if len(list) == 0 || len(urls) == 0 {
		return
	}
	client := netproxy.NewClient()
	for i := range list {
		if list[i].Size > 0 {
			continue
		}
		u := urls[list[i].Version+"|"+list[i].Build]
		if u == "" {
			continue
		}
		hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		req, err := http.NewRequestWithContext(hctx, http.MethodHead, u, nil)
		if err == nil {
			req.Header.Set("User-Agent", "reims-go")
			resp, err := client.Do(req)
			if err == nil {
				if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
					list[i].Size = resp.ContentLength
				}
				resp.Body.Close()
			}
		}
		cancel()
	}
}

// DownloadIPSW downloads (or resumes) a macOS UniversalMac IPSW via
// `reims-restore download <version> --cache <InstallersDir>` under the shared
// installers directory lock.
func (c *Client) DownloadIPSW(ctx context.Context, version string, onUpdate func(Update)) (*Result, error) {
	if strings.TrimSpace(c.Restore) == "" {
		return nil, errors.New("reims-restore binary not configured in active runtime")
	}
	v := strings.TrimSpace(version)
	if v == "" || strings.EqualFold(v, "list") {
		v = "latest"
	}
	if onUpdate == nil {
		onUpdate = func(Update) {}
	}
	if err := os.MkdirAll(c.InstallersDir, 0o755); err != nil {
		return nil, err
	}
	unlock, err := c.lock(ctx, onUpdate)
	if err != nil {
		return nil, err
	}
	defer unlock()

	cmd := exec.CommandContext(ctx, c.Restore, "download", v, "--cache", c.InstallersDir)
	configureCmd(cmd)
	cmd.Env = c.Env
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("run %s: %w", c.Restore, err)
	}

	var lastErrLine string
	sc := bufio.NewScanner(stderr)
	sc.Split(scanCRorLF)
	sc.Buffer(make([]byte, 32*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lastErrLine = trimmed
		}
		if u, ok := ParseRestoreProgressLine(line); ok {
			onUpdate(u)
		}
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if waitErr != nil {
		return nil, fmt.Errorf("reims-restore download: %w (%s)", waitErr, lastErrLine)
	}

	var imagePath string
	for _, raw := range strings.Split(stdout.String(), "\n") {
		if s := strings.TrimSpace(raw); s != "" {
			imagePath = s
		}
	}
	if imagePath == "" {
		return nil, errors.New("reims-restore download succeeded without printing IPSW path")
	}
	desc := Describe(filepath.Base(imagePath))
	ver := desc.Version
	if ver == "" && !strings.EqualFold(v, "latest") {
		ver = v
	}
	return &Result{
		Image:   imagePath,
		Version: ver,
		Build:   desc.Build,
	}, nil
}

// FinishEACS runs `reims-restore finish-eacs <vmDir>` after an ARM64 VM's
// first boot created the Data volume and reset, preparing it to boot into
// macOS Setup Assistant.
func (c *Client) FinishEACS(ctx context.Context, vmDir string) error {
	if strings.TrimSpace(c.Restore) == "" {
		return errors.New("reims-restore binary not configured in active runtime")
	}
	if strings.TrimSpace(vmDir) == "" {
		return errors.New("vm directory is required for finish-eacs")
	}
	cmd := exec.CommandContext(ctx, c.Restore, "finish-eacs", vmDir)
	configureCmd(cmd)
	cmd.Env = c.Env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		msg = strings.TrimPrefix(msg, "Error: ")
		return fmt.Errorf("reims-restore finish-eacs: %s", firstNonEmpty(msg, err.Error()))
	}
	return nil
}

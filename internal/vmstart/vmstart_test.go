package vmstart

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
)

func TestCheckWHPX(t *testing.T) {
	pZh := &Prep{cfg: config.Config{Locale: i18n.ZhCN}}
	pEn := &Prep{cfg: config.Config{Locale: i18n.EnUS}}

	if err := pZh.CheckWHPX(host.Report{WHPX: host.WHPXReady}); err != nil {
		t.Fatalf("WHPXReady should pass, got %v", err)
	}
	if err := pZh.CheckWHPX(host.Report{WHPX: host.WHPXNoHypervisor}); err == nil || !strings.Contains(err.Error(), "hypervisorlaunchtype") {
		t.Fatalf("WHPXNoHypervisor (zh-CN) = %v", err)
	}
	if err := pEn.CheckWHPX(host.Report{WHPX: host.WHPXNoHypervisor}); err == nil || !strings.Contains(err.Error(), "unrelated to disk space") {
		t.Fatalf("WHPXNoHypervisor (en-US) = %v", err)
	}
	if err := pZh.CheckWHPX(host.Report{WHPX: host.WHPXMissing}); err == nil || !strings.Contains(err.Error(), "WHPX") {
		t.Fatalf("WHPXMissing (zh-CN) = %v", err)
	}
	if err := pEn.CheckWHPX(host.Report{WHPX: host.WHPXUnsupported}); err == nil || !strings.Contains(err.Error(), "1803") {
		t.Fatalf("WHPXUnsupported (en-US) = %v", err)
	}
}

func TestWaitForCommitMemoryImmediateWhenSufficient(t *testing.T) {
	waited := false
	ok := waitForCommitMemory(
		context.Background(),
		"8G",
		time.Second,
		5*time.Millisecond,
		func() (float64, bool) { return 11.7, true },
		func(float64, float64) { waited = true },
	)
	if !ok {
		t.Fatal("want true when commit memory is already sufficient")
	}
	if waited {
		t.Fatal("onWait should not be called when memory is already sufficient")
	}
}

func TestWaitForCommitMemoryReclaimsAfterExit(t *testing.T) {
	var calls atomic.Int32
	samples := []float64{6.7, 6.7, 11.7}
	var waitCalls int
	var gotAvail, gotNeed float64

	ok := waitForCommitMemory(
		context.Background(),
		"8G",
		time.Second,
		5*time.Millisecond,
		func() (float64, bool) {
			idx := int(calls.Add(1)) - 1
			if idx >= len(samples) {
				idx = len(samples) - 1
			}
			return samples[idx], true
		},
		func(avail, needed float64) {
			waitCalls++
			gotAvail, gotNeed = avail, needed
		},
	)
	if !ok {
		t.Fatal("want true once Windows reclaims commit memory")
	}
	if waitCalls != 1 {
		t.Fatalf("onWait calls = %d, want 1", waitCalls)
	}
	if gotAvail != 6.7 || gotNeed != 8+host.StartMarginGB {
		t.Fatalf("onWait = (%.1f, %.1f), want (6.7, %.1f)", gotAvail, gotNeed, 8+host.StartMarginGB)
	}
}

func TestWaitForCommitMemoryTimeoutAndCancel(t *testing.T) {
	ok := waitForCommitMemory(
		context.Background(),
		"8G",
		30*time.Millisecond,
		5*time.Millisecond,
		func() (float64, bool) { return 6.7, true },
		nil,
	)
	if ok {
		t.Fatal("want false when commit memory stays below threshold")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ok = waitForCommitMemory(
		ctx,
		"8G",
		time.Second,
		5*time.Millisecond,
		func() (float64, bool) { return 6.7, true },
		nil,
	)
	if ok {
		t.Fatal("want false when context is cancelled")
	}

	if !waitForCommitMemory(context.Background(), "8G", time.Second, 5*time.Millisecond, func() (float64, bool) { return 0, false }, nil) {
		t.Fatal("want true when CommitAvailGB probe is unavailable")
	}
}

func TestPrepareArm64EACS(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "isc.pre-eacs"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	var logs []string
	var finishedDir string
	p := &Prep{
		cfg: config.Config{Locale: i18n.EnUS},
		log: func(s string) { logs = append(logs, s) },
		FinishEACS: func(_ context.Context, vmDir string) error {
			finishedDir = vmDir
			return os.Remove(filepath.Join(vmDir, "isc.pre-eacs"))
		},
	}
	cur := &reims.VMDetail{
		Name:      "arm1",
		Kind:      "arm64 macOS guest (vmapple and Ambrosia, WHPX)",
		Directory: dir,
	}

	// First boot: logs/qemu.log absent -> log guidance, do not call FinishEACS.
	p.Prepare(context.Background(), "arm1", host.Report{}, cur)
	if finishedDir != "" {
		t.Fatalf("FinishEACS should not run before first boot, got %q", finishedDir)
	}
	if !cur.EACSFirstBootPending || len(logs) == 0 || !strings.Contains(logs[0], "First boot") {
		t.Fatalf("unexpected first-boot state: pending=%v logs=%v", cur.EACSFirstBootPending, logs)
	}

	// Second boot: logs/qemu.log present -> auto-run FinishEACS.
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logs", "qemu.log"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	logs = nil
	p.Prepare(context.Background(), "arm1", host.Report{}, cur)
	if finishedDir != dir {
		t.Fatalf("FinishEACS dir = %q, want %q", finishedDir, dir)
	}
	if cur.NeedsEACSFinish {
		t.Fatal("NeedsEACSFinish should be cleared after FinishEACS")
	}
}

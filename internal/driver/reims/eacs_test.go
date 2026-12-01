package reims

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
)

func TestNeedsEACS(t *testing.T) {
	dir := t.TempDir()
	if NeedsEACS(dir) {
		t.Fatalf("empty dir should not need EACS")
	}
	if err := os.WriteFile(filepath.Join(dir, "isc.pre-eacs"), []byte("isc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if NeedsEACS(dir) {
		t.Fatalf("only isc.pre-eacs should not report NeedsEACS")
	}
	if err := os.WriteFile(filepath.Join(dir, "aux.pre-eacs"), []byte("aux"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !NeedsEACS(dir) {
		t.Fatalf("dir with isc.pre-eacs and aux.pre-eacs should report NeedsEACS")
	}
}

func TestArm64CreateArgsAndPostCreateSetOpts(t *testing.T) {
	opts := CreateOpts{
		Name:       "macos-27",
		Arch:       "arm64",
		SourceMode: "ipsw",
		IPSW:       "27.2.1",
		CPUs:       6,
		Memory:     "8G",
		DiskSize:   "128G",
		Graphics:   "reims-vgpu",
	}
	if !opts.IsArm64() {
		t.Fatalf("expected IsArm64() == true")
	}
	args, err := BuildCreateArgs(opts)
	if err != nil {
		t.Fatalf("BuildCreateArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--ipsw 27.2.1") {
		t.Fatalf("expected --ipsw 27.2.1 in args, got %q", joined)
	}
	if strings.Contains(joined, "--macos") || strings.Contains(joined, "--offline") {
		t.Fatalf("arm64 args must not include --macos/--offline: %q", joined)
	}

	post, ok := PostCreateSetOpts(opts)
	if !ok {
		t.Fatalf("expected PostCreateSetOpts for capture=false default")
	}
	if post.DiskController != "" {
		t.Fatalf("arm64 PostCreateSetOpts must NOT set DiskController, got %q", post.DiskController)
	}

	// Verify vmware-svga is rejected for arm64.
	bad := opts
	bad.Graphics = "vmware-svga"
	issues := ValidateCreateLocalized(bad, host.Report{LogicalCPUs: 16, TotalRAMGB: 32}, i18n.EnUS)
	found := false
	for _, iss := range issues {
		if iss.Field == "graphics" && iss.Code == "arm64_requires_vgpu" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected arm64_requires_vgpu validation issue, got %+v", issues)
	}
}

func TestGuestToolsUSBBusByArch(t *testing.T) {
	x64 := MergeGuestToolsArgsForArch("", `D:\cache\tools.img`, false)
	if !strings.Contains(x64, "bus=xhci.0") {
		t.Fatalf("expected x86-64 bus=xhci.0, got %q", x64)
	}
	arm := MergeGuestToolsArgsForArch("", `D:\cache\tools.img`, true)
	if !strings.Contains(arm, "bus=usb-bus.0") {
		t.Fatalf("expected arm64 bus=usb-bus.0, got %q", arm)
	}
}

func TestParseShowArm64(t *testing.T) {
	const raw = `macos-27
  state      stopped
  kind       arm64 macOS guest (vmapple and Ambrosia, emulated by TCG)
  directory  D:\Data\vms\macos-27
  cpus       6
  memory     8G
  disk       disk.img (128G)
  aux        aux.img.trimmed
  ecid       0x1234567890abcdef
  graphics   reims-vgpu
  display    one, in a window opening at 1920x1080
`
	d := ParseShow("macos-27", raw)
	if !d.IsArm64() || d.Arch != "arm64" {
		t.Fatalf("expected arm64 detail, got arch=%q kind=%q", d.Arch, d.Kind)
	}
	if d.Aux != "aux.img.trimmed" || d.ECID != "0x1234567890abcdef" {
		t.Fatalf("expected aux/ecid parsed, got aux=%q ecid=%q", d.Aux, d.ECID)
	}
}

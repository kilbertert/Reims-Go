package reims

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
)

func TestBuildCreateArgs(t *testing.T) {
	logs := true
	args, err := BuildCreateArgs(CreateOpts{
		Name:     "dev-mac",
		Dir:      `D:\VMs\dev-mac`,
		MacOS:    "tahoe",
		CPUs:     8,
		Memory:   "16G",
		DiskSize: "128G",
		GPU:      `C:\nv-vk64.json`,
		Logs:     &logs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{
		"create", "dev-mac",
		"--dir", `D:\VMs\dev-mac`,
		"--macos", "tahoe",
		"--cpus", "8",
		"--memory", "16G",
		"--disk-size", "128G",
		"--gpu", `C:\nv-vk64.json`,
		"--logs", "true",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args mismatch:\n got: %v\nwant: %v", args, want)
	}
}

func TestParseShowRedactsMACAndDetectsInstaller(t *testing.T) {
	sample := `m0
  state         stopped
  kind          x86-64 macOS guest (q35 and OpenCore, WHPX)
  directory     D:\Data\vms\m0
  cpus          8
  memory        12G
  disk          disk.qcow2 (qcow2, SATA)
  graphics      reims-vgpu, its own GPU device and macOS drivers
  display       one, in a window opening at 1920x1080, whose size the guest follows
  gpu           automatic: the only GPU, or a discrete one before an integrated one
  opencore      D:\Data\vms\m0\opencore.qcow2
  installer     D:\Data\vms\m0\installer.img
  cpu model     Skylake-Client-noTSX-IBRS
  audio         on
  network       user, mac 52:54:00:12:34:56
  logs          on (info)
  stop timeout  90 s`
	d := ParseShow("m0", sample)
	if d.CPUs != 8 || d.Memory != "12G" || d.Resolution != "1920x1080" || !d.HasInstaller {
		t.Fatalf("unexpected parsed detail: %+v", d)
	}
	if d.NetworkSummary == "" || d.NetworkSummary == "user, mac 52:54:00:12:34:56" {
		t.Fatalf("expected MAC to be redacted, got %q", d.NetworkSummary)
	}
}

func TestOfflineCreateTurnsNetworkOff(t *testing.T) {
	args, err := BuildCreateArgs(CreateOpts{Name: "m1", MacOS: "26.7.3", Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(args, " ")
	if got != "create m1 --macos 26.7.3 --offline --network false" {
		t.Fatalf("args = %q", got)
	}
	on := true
	args, _ = BuildCreateArgs(CreateOpts{Name: "m1", MacOS: "26.7.3", Offline: true, Network: &on})
	if got := strings.Join(args, " "); !strings.HasSuffix(got, "--network true") {
		t.Fatalf("explicit network kept: %q", got)
	}
	args, _ = BuildCreateArgs(CreateOpts{Name: "m1", Installer: `D:\i.img`, Offline: true})
	if got := strings.Join(args, " "); strings.Contains(got, "--offline") {
		t.Fatalf("--offline only goes with --macos: %q", got)
	}
}

func TestParseShowCaptureOffAndInlineSSHPort(t *testing.T) {
	sample := `macos-tahoe
  state         running, pid 1234
  cpus          8
  memory        16G
  disk          disk.qcow2 (qcow2, NVMe)
  display       one, in a window opening at 1920x1080, whose size the guest follows
  capture       off: the windows never capture the mouse or the keyboard
  network       user, mac 52:54:00:3c:ce:59, ssh on 127.0.0.1:2222`
	d := ParseShow("macos-tahoe", sample)
	if d.Capture {
		t.Fatalf("expected Capture=false for 'off: ...', got true")
	}
	if d.SSHPort != 2222 {
		t.Fatalf("expected SSHPort=2222, got %d", d.SSHPort)
	}
}

func TestParseShowStateDropsPID(t *testing.T) {
	for raw, want := range map[string]string{
		"running (pid 22032)": "running",
		"running, pid 1234":   "running",
		"stopped":             "stopped",
		"broken: no disk":     "broken",
	} {
		d := ParseShow("m0", "m0\n  state         "+raw+"\n  cpus          4")
		if d.State != want {
			t.Errorf("state %q parsed as %q, want %q", raw, d.State, want)
		}
	}
}

// reims-ctl 3731afd prints one display as "display  one, ..." and several as
// "displays  2, in 2 windows ..."; both must read back.
func TestParseShowDisplayCount(t *testing.T) {
	cases := []struct {
		line     string
		want     int
		wantRes  string
		borderle bool
	}{
		{"  display       one, in a window opening at 1920x1080, whose size the guest follows", 1, "1920x1080", false},
		{"  displays      2, in 2 windows opening at 1920x1080, whose sizes the guest follows", 2, "1920x1080", false},
		{"  displays      4, in 4 windows opening at 2560x1600, whose sizes the guest follows", 4, "2560x1600", false},
		// Borderless lines name no size; Resolution keeps its default.
		{"  displays      2, in 2 borderless windows, each filling its screen", 2, "1920x1080", true},
		{"  display       one, filling its screen, borderless", 1, "1920x1080", true},
	}
	for _, c := range cases {
		d := ParseShow("m0", "m0\n  state         stopped\n"+c.line+"\n")
		if d.Displays != c.want || d.Resolution != c.wantRes || d.Borderless != c.borderle {
			t.Errorf("%q: displays=%d res=%q borderless=%v, want %d %q %v", c.line, d.Displays, d.Resolution, d.Borderless, c.want, c.wantRes, c.borderle)
		}
	}
}

// Lines as reims-ctl 3731afd's describe (crates/reims-ctl/src/cli.rs) prints
// non-default settings.
func TestParseShowNonDefaultLines(t *testing.T) {
	text := "m0\n" +
		"  state         stopped\n" +
		"  disk          disk.qcow2 (qcow2, SATA)\n" +
		"  graphics      VMware SVGA, no GPU acceleration, in QEMU's window\n" +
		"  audio         none\n" +
		"  network       user, mac 52:54:00:12:34:56\n" +
		"  logs          on (trace)\n" +
		"  stop timeout  none: stop waits until the guest shuts down\n"
	d := ParseShow("m0", text)
	if d.Graphics != "vmware-svga" {
		t.Errorf("graphics = %q, want vmware-svga", d.Graphics)
	}
	if d.StopTimeout != 0 {
		t.Errorf("stop timeout = %d, want 0 (no limit)", d.StopTimeout)
	}
	if d.DiskController != "ahci" {
		t.Errorf("disk controller = %q, want ahci", d.DiskController)
	}
	if !d.Audio || d.AudioBackend != "none" {
		t.Errorf("audio = %v/%q, want on with backend none", d.Audio, d.AudioBackend)
	}
	if !d.Network || d.SSHPort != 0 {
		t.Errorf("network = %v ssh %d, want on with no ssh port", d.Network, d.SSHPort)
	}
	if !d.Logs || d.LogLevel != "trace" {
		t.Errorf("logs = %v/%q, want on (trace)", d.Logs, d.LogLevel)
	}
	if d := ParseShow("m0", "m0\n  graphics      reims-vgpu, its own GPU device and macOS drivers\n  stop timeout  30 s\n"); d.Graphics != "reims-vgpu" || d.StopTimeout != 30 {
		t.Errorf("reims-vgpu / 30 s parsed as %q / %d", d.Graphics, d.StopTimeout)
	}
}

func TestParseShowArm64DefaultsVirtioAndValidateArm64CPUs(t *testing.T) {
	sample := `macos-27
  state         stopped
  kind          arm64 macOS guest (vmapple and Ambrosia, emulated by TCG)
  directory     D:\Data\vms\macos-27
  cpus          4
  memory        16G
  disk          disk.img (raw)
  graphics      reims-vgpu, its own GPU device and macOS drivers`
	d := ParseShow("macos-27", sample)
	if !d.IsArm64() || d.DiskController != "virtio" {
		t.Fatalf("arm64 ParseShow = %+v, want arch=arm64 disk_controller=virtio", d)
	}

	rep := host.Report{
		LogicalCPUs:    20,
		HasHybridCores: true,
		PCoreCount:     6,
		ECoreCount:     8,
		TotalRAMGB:     39.7,
		CommitLimitGB:  48.0,
		CommitAvailGB:  24.0,
	}
	if iss := ValidateSetLocalized(SetOpts{Name: "macos-27", CPUs: 4, Memory: "16G"}, d, rep, i18n.ZhCN); len(iss) != 0 {
		t.Fatalf("4 vCPU / 16G should be valid, got %+v", iss)
	}
	iss8 := ValidateSetLocalized(SetOpts{Name: "macos-27", CPUs: 8, Memory: "16G"}, d, rep, i18n.ZhCN)
	if len(iss8) != 1 || iss8[0].Code != "arm64_tcg_cpus" {
		t.Fatalf("8 vCPU on arm64 should return arm64_tcg_cpus, got %+v", iss8)
	}
	issCreate := ValidateCreateLocalized(CreateOpts{Name: "m27", Arch: "arm64", SourceMode: "ipsw", IPSW: "latest", CPUs: 8, Memory: "16G"}, rep, i18n.EnUS)
	foundCap := false
	for _, it := range issCreate {
		if it.Code == "arm64_tcg_cpus" {
			foundCap = true
		}
	}
	if !foundCap {
		t.Fatalf("expected arm64_tcg_cpus issue on create with 8 vCPUs, got %+v", issCreate)
	}
}

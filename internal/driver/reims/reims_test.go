package reims

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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

func TestArm64CreateAndShow(t *testing.T) {
	args, err := BuildCreateArgs(CreateOpts{
		Name:       "arm-mac",
		SourceMode: "ipsw",
		IPSW:       "latest",
		CPUs:       6,
		Memory:     "8G",
		DiskSize:   "128G",
		Graphics:   "reims-vgpu",
	})
	if err != nil {
		t.Fatalf("BuildCreateArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--ipsw latest") {
		t.Fatalf("missing --ipsw latest: %q", joined)
	}
	if strings.Contains(joined, "--macos") || strings.Contains(joined, "--installer") {
		t.Fatalf("IPSW create must not emit x86 flags: %q", joined)
	}

	// PostCreateSetOpts must skip disk-controller on IPSW/ARM64 VMs.
	so, need := PostCreateSetOpts(CreateOpts{Name: "arm-mac", SourceMode: "ipsw", IPSW: "latest"})
	if !need || so.DiskController != "" || so.Capture == nil || *so.Capture {
		t.Fatalf("PostCreateSetOpts(ipsw) = %+v, need=%v", so, need)
	}

	// ParseShow recognizes arm64/vmapple kind and defaults disk controller to virtio.
	showText := "arm-mac\n" +
		"  state         stopped\n" +
		"  kind          arm64 macOS guest (vmapple and Ambrosia, WHPX)\n" +
		"  directory     D:\\vms\\arm-mac\n" +
		"  cpus          6\n" +
		"  memory        8G\n" +
		"  disk          disk.img (raw)\n" +
		"  aux           aux.img\n" +
		"  ecid          0x1234567890abcdef\n" +
		"  graphics      reims-vgpu, its own GPU device and macOS drivers\n"
	d := ParseShow("arm-mac", showText)
	if !d.IsArm64() {
		t.Fatalf("expected IsArm64()=true, kind=%q", d.Kind)
	}
	if d.DiskController != "virtio" {
		t.Fatalf("DiskController = %q, want virtio", d.DiskController)
	}

	// PopulateEACSState distinguishes first-boot pending vs finish-eacs needed.
	dir := t.TempDir()
	d.Directory = dir
	if err := os.WriteFile(filepath.Join(dir, "isc.pre-eacs"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	PopulateEACSState(&d)
	if !d.EACSFirstBootPending || d.NeedsEACSFinish {
		t.Fatalf("before first boot: pending=%v needsFinish=%v", d.EACSFirstBootPending, d.NeedsEACSFinish)
	}
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logs", "qemu.log"), []byte("booted"), 0o644); err != nil {
		t.Fatal(err)
	}
	PopulateEACSState(&d)
	if d.EACSFirstBootPending || !d.NeedsEACSFinish {
		t.Fatalf("after first boot: pending=%v needsFinish=%v", d.EACSFirstBootPending, d.NeedsEACSFinish)
	}
}

package reims

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildDeleteArgs(t *testing.T) {
	got := BuildDeleteArgs("macos-tahoe", false)
	want := []string{"delete", "--yes", "macos-tahoe"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildDeleteArgs(keepFiles=false) = %v, want %v", got, want)
	}
	gotKeep := BuildDeleteArgs("macos-tahoe", true)
	wantKeep := []string{"delete", "--yes", "macos-tahoe", "--keep-files"}
	if !reflect.DeepEqual(gotKeep, wantKeep) {
		t.Fatalf("BuildDeleteArgs(keepFiles=true) = %v, want %v", gotKeep, wantKeep)
	}
}

func TestRedactLogLine(t *testing.T) {
	got := RedactLogLine("mac 52:54:00:12:34:56 serial C02ABCDEFGH")
	if got != "mac [redacted] serial [redacted]" {
		t.Fatalf("RedactLogLine = %q", got)
	}
}

func TestCleanAbortedCreateDir(t *testing.T) {
	dataDir := t.TempDir()
	vmDir := filepath.Join(dataDir, "reims-ctl", "vms", "macos-tahoe")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, creatingMarker), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "disk.qcow2"), []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Refuses if VM is registered.
	removed, err := CleanAbortedCreateDir(dataDir, CreateOpts{Name: "macos-tahoe"}, []VMListItem{{Name: "macos-tahoe"}})
	if err != nil || removed != "" {
		t.Fatalf("expected skip for registered VM, got removed=%q err=%v", removed, err)
	}

	// Refuses if vm.toml exists.
	tomlPath := filepath.Join(vmDir, "vm.toml")
	if err := os.WriteFile(tomlPath, []byte("cpus = 8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err = CleanAbortedCreateDir(dataDir, CreateOpts{Name: "macos-tahoe"}, nil)
	if err != nil || removed != "" {
		t.Fatalf("expected skip when vm.toml exists, got removed=%q err=%v", removed, err)
	}
	_ = os.Remove(tomlPath)

	// Cleans when unregistered, .reims-ctl-creating exists, and vm.toml is absent.
	removed, err = CleanAbortedCreateDir(dataDir, CreateOpts{Name: "macos-tahoe"}, nil)
	if err != nil || removed != vmDir {
		t.Fatalf("expected removal of %q, got removed=%q err=%v", vmDir, removed, err)
	}
	if _, err := os.Stat(vmDir); !os.IsNotExist(err) {
		t.Fatalf("expected %q to be deleted, stat err=%v", vmDir, err)
	}

	// Refuses arbitrary non-empty directory without marker.
	customDir := filepath.Join(t.TempDir(), "user-folder")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "notes.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err = CleanAbortedCreateDir(dataDir, CreateOpts{Name: "other", Dir: customDir}, nil)
	if err != nil || removed != "" {
		t.Fatalf("expected skip without marker, got removed=%q err=%v", removed, err)
	}
}

func TestWHPXNestedVirtCompat(t *testing.T) {
	sampleErr := "2026-11-28T13:04:47Z qemu: -accel whpx: WHPX: Failed to enable nested virtualization, hr=80370302\n"
	if !IsWHPXNestedVirtError(sampleErr) {
		t.Fatalf("expected IsWHPXNestedVirtError to match")
	}
	if IsWHPXNestedVirtError("some unrelated error") {
		t.Fatalf("unexpected match on unrelated error")
	}

	if got := MergeKernelIrqchipOffArgs(""); got != "-machine kernel-irqchip=off" {
		t.Fatalf("MergeKernelIrqchipOffArgs(empty) = %q", got)
	}
	existing := "-no-reboot -qmp tcp:127.0.0.1:45555,server=on,wait=off"
	want := existing + " -machine kernel-irqchip=off"
	if got := MergeKernelIrqchipOffArgs(existing); got != want {
		t.Fatalf("MergeKernelIrqchipOffArgs = %q, want %q", got, want)
	}
	// Idempotent when already set.
	if got := MergeKernelIrqchipOffArgs(want); got != want {
		t.Fatalf("expected idempotent merge, got %q", got)
	}
	if !HasKernelIrqchipArg("-accel whpx,kernel-irqchip=on") {
		t.Fatalf("expected HasKernelIrqchipArg to detect accel form")
	}
}

func TestIsWHPXNoAcceleratorError(t *testing.T) {
	sample := "2026-11-29T18:01:40.594876Z qemu-system-x86_64.exe: -accel whpx: WHPX: No accelerator found, hr=00000000\n" +
		"2026-11-29T18:01:40.596903Z qemu-system-x86_64.exe: -accel whpx: failed to initialize whpx: No space left on device\n"
	if !IsWHPXNoAcceleratorError(sample) {
		t.Fatalf("expected IsWHPXNoAcceleratorError to match WHPX ENOSPC output")
	}
	if !IsWHPXNoAcceleratorError("qemu: -accel whpx: failed to initialize whpx: No space left on device") {
		t.Fatalf("expected IsWHPXNoAcceleratorError to match ENOSPC line alone")
	}
	if IsWHPXNoAcceleratorError("write disk.qcow2: No space left on device") {
		t.Fatalf("must not misclassify genuine disk-full error as WHPX error")
	}
}

func TestDiagnoseGPULog(t *testing.T) {
	lost := "reims-vgpu: the rt platform's device on AMD Radeon (TM) Graphics (1002:15e7) was lost at vkQueueSubmit2 (ERROR_DEVICE_LOST)"
	if code, detail := DiagnoseGPULog(lost); code != "gpu_device_lost" || detail == "" {
		t.Fatalf("DiagnoseGPULog(lost) = (%q, %q), want gpu_device_lost", code, detail)
	}
	floor := "reims-vgpu: no physical device meets the floor (VK_ERROR_INCOMPATIBLE_DRIVER)"
	if code, detail := DiagnoseGPULog(floor); code != "gpu_vulkan_floor" || detail == "" {
		t.Fatalf("DiagnoseGPULog(floor) = (%q, %q), want gpu_vulkan_floor", code, detail)
	}
	if code, _ := DiagnoseGPULog("normal boot log line"); code != "" {
		t.Fatalf("expected empty code for normal log, got %q", code)
	}
}

func TestMergeAndStripOfflineHelperArgs(t *testing.T) {
	base := `-no-reboot -qmp tcp:127.0.0.1:45555,server=on,wait=off -machine kernel-irqchip=off`
	merged := MergeOfflineHelperArgs(base, `D:\Data\reims-go\cache\reims-helper.img`)
	if !strings.Contains(merged, "id=reimshelp,if=none,format=raw,readonly=on,file=D:/Data/reims-go/cache/reims-helper.img") {
		t.Fatalf("unexpected merged helper args: %q", merged)
	}
	merged2 := MergeOfflineHelperArgs(merged, `D:\My Data\helper,v2.img`)
	if strings.Count(merged2, "id=reimshelp,") != 1 || !strings.Contains(merged2, "helper,,v2.img") {
		t.Fatalf("expected idempotent replace with comma escape: %q", merged2)
	}
	stripped := StripOfflineHelperArgs(merged2)
	if stripped != base {
		t.Fatalf("StripOfflineHelperArgs = %q, want %q", stripped, base)
	}
}

func TestBuildUpdateOpenCoreArgs(t *testing.T) {
	gotOn := strings.Join(BuildUpdateOpenCoreArgs("macos-tahoe", true), " ")
	if gotOn != "update-opencore macos-tahoe --boot-selection=true" {
		t.Fatalf("BuildUpdateOpenCoreArgs(true) = %q", gotOn)
	}
	gotOff := strings.Join(BuildUpdateOpenCoreArgs("macos-tahoe", false), " ")
	if gotOff != "update-opencore macos-tahoe --boot-selection=false" {
		t.Fatalf("BuildUpdateOpenCoreArgs(false) = %q", gotOff)
	}
}

func TestCreateDefaultNVMeAndPreview(t *testing.T) {
	opts := CreateOpts{Name: "macos-tahoe", MacOS: "tahoe", CPUs: 8, Memory: "16G"}
	if got := EffectiveCreateDiskController(opts); got != "nvme" {
		t.Fatalf("EffectiveCreateDiskController default = %q, want nvme", got)
	}
	if EffectiveCreateCapture(opts) {
		t.Fatalf("EffectiveCreateCapture default = true, want false")
	}
	cmd, err := PreviewCreateCommand(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, "&& reims-ctl set macos-tahoe --disk-controller nvme --capture false") {
		t.Fatalf("PreviewCreateCommand missing nvme + capture=false set step: %q", cmd)
	}
	opts.DiskController = "ahci"
	on := true
	opts.Capture = &on
	cmdAhciCaptureOn, err := PreviewCreateCommand(opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cmdAhciCaptureOn, "&& reims-ctl set") {
		t.Fatalf("PreviewCreateCommand should omit set step for ahci + capture=true: %q", cmdAhciCaptureOn)
	}
}

func TestMergeAndStripGuestToolsArgs(t *testing.T) {
	base := `-drive id=reimshelp,if=none,format=raw,readonly=on,file=D:/help.img -device usb-storage,id=reimshelp-dev,drive=reimshelp,bus=xhci.0`
	merged := MergeGuestToolsArgs(base, `D:\Data\reims-go\cache\m0-tools.img`)
	if !HasGuestToolsArgs(merged) || !strings.Contains(merged, "id=reimshelp,") {
		t.Fatalf("expected both reimshelp and reimstools coexisting: %q", merged)
	}
	stripped := StripGuestToolsArgs(merged)
	if stripped != base || HasGuestToolsArgs(stripped) {
		t.Fatalf("StripGuestToolsArgs = %q, want %q", stripped, base)
	}
}

func TestDiskImportAndCoWArgs(t *testing.T) {
	if !NeedsDiskConversion(`D:\vms\mac.vmdk`) || !NeedsDiskConversion(`D:\vms\mac.RAW`) {
		t.Fatalf("expected .vmdk and .raw to need conversion")
	}
	if NeedsDiskConversion(`D:\vms\disk.qcow2`) || NeedsDiskConversion(`D:\vms\disk.img`) {
		t.Fatalf("did not expect .qcow2/.img to need conversion")
	}
	conv := strings.Join(BuildConvertToQCOW2Args("in.vmdk", "out.qcow2"), " ")
	if conv != "convert -O qcow2 in.vmdk out.qcow2" {
		t.Fatalf("BuildConvertToQCOW2Args = %q", conv)
	}
	cow := strings.Join(BuildCoWOverlayArgs("golden.qcow2", "cow-dev.qcow2"), " ")
	if cow != "create -f qcow2 -b golden.qcow2 -F qcow2 cow-dev.qcow2" {
		t.Fatalf("BuildCoWOverlayArgs = %q", cow)
	}
}

func TestArm64TCGCPUFastPathArgs(t *testing.T) {
	want := "-cpu " + Arm64TCGFastCPUValue
	if got := MergeArm64TCGCPUArgs(""); got != want {
		t.Fatalf("MergeArm64TCGCPUArgs(empty) = %q, want %q", got, want)
	}
	// Idempotent when managed flag already present.
	if got := MergeArm64TCGCPUArgs(want); got != want {
		t.Fatalf("MergeArm64TCGCPUArgs(managed) = %q, want %q", got, want)
	}
	if HasCustomCPUArg(want) {
		t.Fatalf("HasCustomCPUArg must be false for managed flag %q", want)
	}
	// Respects user custom -cpu flag without duplicating.
	custom := "-cpu cortex-a76 -d guest_errors"
	if !HasCustomCPUArg(custom) {
		t.Fatalf("HasCustomCPUArg must be true for %q", custom)
	}
	if got := MergeArm64TCGCPUArgs(custom); got != custom {
		t.Fatalf("MergeArm64TCGCPUArgs(custom) = %q, want %q", got, custom)
	}
	// Strip removes only managed -cpu flag, preserving custom -cpu and other args.
	if got := StripArm64TCGCPUArgs("-d guest_errors " + want); got != "-d guest_errors" {
		t.Fatalf("StripArm64TCGCPUArgs = %q", got)
	}
	if got := StripArm64TCGCPUArgs(custom); got != custom {
		t.Fatalf("StripArm64TCGCPUArgs stripped custom -cpu: %q", got)
	}
}

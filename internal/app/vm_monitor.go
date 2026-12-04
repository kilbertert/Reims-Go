package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/vmstart"
)

// vmMonitors holds per-VM background log tailers & boot/install heartbeats.
var vmMonitors = struct {
	mu      sync.Mutex
	seq     uint64
	entries map[string]struct {
		id     uint64
		cancel context.CancelFunc
	}
}{
	entries: map[string]struct {
		id     uint64
		cancel context.CancelFunc
	}{},
}

func stopVMMonitor(name string) {
	vmMonitors.mu.Lock()
	if cur, ok := vmMonitors.entries[name]; ok {
		cur.cancel()
		delete(vmMonitors.entries, name)
	}
	vmMonitors.mu.Unlock()
}

func stopAllVMMonitors() {
	vmMonitors.mu.Lock()
	for name, cur := range vmMonitors.entries {
		cur.cancel()
		delete(vmMonitors.entries, name)
	}
	vmMonitors.mu.Unlock()
}

func (a *App) startVMMonitor(name string, detail reims.VMDetail, startAt time.Time) {
	if detail.Directory == "" {
		stopVMMonitor(name)
		return
	}
	ctx, cancel := context.WithCancel(a.baseCtx())
	vmMonitors.mu.Lock()
	if cur, ok := vmMonitors.entries[name]; ok {
		cur.cancel()
	}
	vmMonitors.seq++
	myID := vmMonitors.seq
	vmMonitors.entries[name] = struct {
		id     uint64
		cancel context.CancelFunc
	}{id: myID, cancel: cancel}
	vmMonitors.mu.Unlock()

	a.mu.Lock()
	loc := a.cfg.Locale
	a.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			vmMonitors.mu.Lock()
			if cur, ok := vmMonitors.entries[name]; ok && cur.id == myID {
				delete(vmMonitors.entries, name)
			}
			vmMonitors.mu.Unlock()
		}()

		serialPath := filepath.Join(detail.Directory, "logs", "serial.log")
		qemuPath := filepath.Join(detail.Directory, "logs", "qemu.log")
		diskPath := resolveVMDiskPath(detail)

		// Only read logs belonging to this boot (ignore files last touched before StartVM).
		serial := logTail{offset: initialLogOffset(serialPath, startAt)}
		qemu := logTail{offset: initialLogOffset(qemuPath, startAt)}
		seenEvents := map[string]bool{}

		lastDiskSize := diskActualBytes(diskPath)
		var lastCPU time.Duration
		var hasLastCPU bool
		lastSampleAt := time.Now()
		idleStreak := 0
		stallWarned := false

		logTicker := time.NewTicker(1500 * time.Millisecond)
		hbTicker := time.NewTicker(30 * time.Second)
		defer logTicker.Stop()
		defer hbTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-logTicker.C:
				for _, line := range serial.read(serialPath) {
					a.emitPluginLogLine(name, "serial", line)
					if key, msg := parseSerialMilestone(loc, line); msg != "" && !seenEvents[key] {
						seenEvents[key] = true
						a.emitLog(name, msg)
					}
				}
				for _, line := range qemu.read(qemuPath) {
					a.emitPluginLogLine(name, "qemu", line)
					if key, msg := parseQemuMilestone(loc, line); msg != "" {
						if key != "" && seenEvents[key] {
							continue
						}
						if key != "" {
							seenEvents[key] = true
						}
						a.emitLog(name, msg)
					}
				}
			case <-hbTicker.C:
				pid, running := a.currentVMPID(ctx, name)
				if !running {
					if loc == i18n.ZhCN {
						a.emitLog(name, "[状态] 虚拟机进程已退出")
					} else {
						a.emitLog(name, "[state] VM process exited")
					}
					return
				}
				now := time.Now()
				dt := now.Sub(lastSampleAt).Seconds()
				if dt <= 0 {
					dt = 30
				}
				lastSampleAt = now

				diskNow := diskActualBytes(diskPath)
				diskDelta := diskNow - lastDiskSize
				if diskDelta < 0 {
					diskDelta = 0
				}
				lastDiskSize = diskNow

				cpuPct := -1.0
				if cpuNow, ok := host.ProcessCPUTime(uint32(pid)); ok {
					if hasLastCPU && cpuNow >= lastCPU {
						cpuPct = (cpuNow - lastCPU).Seconds() / dt * 100
					}
					lastCPU = cpuNow
					hasLastCPU = true
				}

				elapsed := time.Since(startAt)
				inEarlyOrInstall := detail.HasInstaller || elapsed < 15*time.Minute
				if !inEarlyOrInstall {
					continue
				}

				if diskDelta < 64*1024 && cpuPct >= 0 && cpuPct < 3.0 {
					idleStreak++
				} else {
					idleStreak = 0
					stallWarned = false
				}

				if msg := formatBootHeartbeat(loc, elapsed, diskNow, diskDelta, cpuPct); msg != "" {
					a.emitLog(name, msg)
				}
				if idleStreak >= 3 && !stallWarned {
					stallWarned = true
					if loc == i18n.ZhCN {
						a.emitLog(name, "[警告] 连续 90 秒几乎无 CPU 与磁盘写入，虚拟机可能停在启动或重启阶段；可切到「QEMU」页签排查，或下次引导时按住 Win+V 查看内核输出")
					} else {
						a.emitLog(name, "[warn] Almost no CPU or disk activity for 90s; VM may be stalled during boot/reboot. Check the QEMU log tab or hold Win+V on next boot for verbose output")
					}
				}
			}
		}
	}()
}

func (a *App) currentVMPID(ctx context.Context, name string) (int, bool) {
	vms, err := a.polledVMs(ctx)
	if err != nil {
		return 0, true // keep watching on transient error
	}
	for _, vm := range vms {
		if vm.Name == name {
			if vm.State == "running" && vm.PID != nil && *vm.PID > 0 {
				return *vm.PID, true
			}
			return 0, false
		}
	}
	return 0, false
}

func initialLogOffset(path string, startAt time.Time) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	// If the log file has not been rotated/modified since before StartVM, start at its end.
	if info.ModTime().Before(startAt.Add(-500 * time.Millisecond)) {
		return info.Size()
	}
	return 0
}

const maxMonitorLine = 64 << 10

type logTail struct {
	offset   int64
	partial  string
	skipping bool // an oversized line continues into the next read
}

func (t *logTail) read(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	// Log rotated or recreated (e.g., new boot overwrote serial.log / qemu.log).
	if info.Size() < t.offset {
		*t = logTail{}
	}
	if info.Size() == t.offset {
		return nil
	}
	const maxChunk = 256 * 1024
	data := make([]byte, min(info.Size()-t.offset, maxChunk))
	n, err := f.ReadAt(data, t.offset)
	if (err != nil && err != io.EOF) || n == 0 {
		return nil
	}
	t.offset += int64(n)
	var lines []string
	for rest := string(data[:n]); rest != ""; {
		line, after, complete := strings.Cut(rest, "\n")
		rest = after
		if t.skipping || len(t.partial)+len(line) > maxMonitorLine {
			t.partial = ""
			t.skipping = !complete
			continue
		}
		if !complete {
			t.partial = strings.Clone(t.partial + line)
			break
		}
		if s := strings.TrimSpace(t.partial + line); s != "" {
			lines = append(lines, s)
		}
		t.partial = ""
	}
	return lines
}

func parseSerialMilestone(loc i18n.Locale, line string) (key, msg string) {
	switch {
	case strings.Contains(line, "BdsDxe: starting Boot"):
		if loc == i18n.ZhCN {
			return "serial:boot", "[引导] UEFI 正在启动 OpenCore 引导程序"
		}
		return "serial:boot", "[boot] UEFI starting OpenCore bootloader"
	case strings.Contains(line, "#[EB|LOG:HANDOFF TO XNU]"), strings.Contains(line, "End of efiboot serial output"):
		if loc == i18n.ZhCN {
			return "serial:xnu", "[引导] OpenCore 已交接 macOS 内核（XNU 正在加载系统与驱动）"
		}
		return "serial:xnu", "[boot] OpenCore handed off to macOS kernel (XNU loading)"
	case strings.Contains(line, "ambrosia: Ambrosia"):
		if loc == i18n.ZhCN {
			return "serial:ambrosia", "[引导] Ambrosia 固件已启动，正在初始化早期控制台与内核扩展"
		}
		return "serial:ambrosia", "[boot] Ambrosia firmware started, staging early console and kexts"
	case strings.Contains(line, "ambrosia: entering the kernel"):
		if loc == i18n.ZhCN {
			return "serial:xnu-arm64", "[引导] Ambrosia 已交接 ARM64 macOS 内核（TCG 跨架构编译执行中，进入桌面约需 2–4 分钟）"
		}
		return "serial:xnu-arm64", "[boot] Ambrosia handed off to ARM64 macOS kernel (TCG cross-arch JIT running; desktop takes ~2-4 min)"
	default:
		return "", ""
	}
}

func parseQemuMilestone(loc i18n.Locale, line string) (key, msg string) {
	// Skip verbose periodic rt-diag stat dumps.
	if strings.Contains(line, "rt-diag") || strings.Contains(line, "rt-presents") {
		return "", ""
	}
	if idx := strings.Index(line, "the rt platform's device: "); idx >= 0 {
		rest := line[idx+len("the rt platform's device: "):]
		if semi := strings.IndexByte(rest, ';'); semi >= 0 {
			rest = rest[:semi]
		}
		if loc == i18n.ZhCN {
			return "qemu:gpu", "[图形] vGPU 已初始化：" + strings.TrimSpace(rest)
		}
		return "qemu:gpu", "[gpu] vGPU initialized: " + strings.TrimSpace(rest)
	}
	if strings.Contains(line, "windows open through SDL") {
		if loc == i18n.ZhCN {
			return "qemu:window", "[窗口] 虚拟机显示窗口已打开"
		}
		return "qemu:window", "[window] VM display window opened"
	}
	if strings.Contains(line, "the device was reset") {
		if loc == i18n.ZhCN {
			return "qemu:reset", "[图形] vGPU 设备已重置"
		}
		return "qemu:reset", "[gpu] vGPU device reset"
	}
	if strings.Contains(line, "the display shows IOSurface") {
		if loc == i18n.ZhCN {
			return "qemu:iosurface", "[图形] WindowServer 已接管显示并输出首个 Metal 桌面帧"
		}
		return "qemu:iosurface", "[gpu] WindowServer presented first Metal desktop frame"
	}
	if strings.Contains(line, "the control completion ring is full") {
		if loc == i18n.ZhCN {
			return "qemu:ring-full", "[图形] 图形事件环短暂阻塞（常见于抹除硬盘或大块磁盘写入期间），请稍候 10–30 秒等待自动恢复，无需强制关闭"
		}
		return "qemu:ring-full", "[gpu] Graphics completion ring briefly stalled (typical during disk erase or heavy disk I/O); wait 10–30s for it to recover automatically"
	}
	// Known benign WHPX advisories: keep out of the activity log so they don't look like errors.
	if strings.Contains(line, "no pre-fault of the pool") ||
		strings.Contains(line, "refuses the TSC deadline timer") {
		return "qemu:benign", ""
	}
	low := strings.ToLower(line)
	if strings.Contains(line, "WHPX:") ||
		strings.Contains(line, " ERROR ") ||
		strings.Contains(low, "error:") ||
		strings.Contains(low, "fatal:") ||
		strings.Contains(low, "failed to ") {
		return "", "[QEMU] " + line
	}
	return "", ""
}

func formatBootHeartbeat(loc i18n.Locale, elapsed time.Duration, diskBytes, diskDelta int64, cpuPct float64) string {
	dur := fmt.Sprintf("%dm%02ds", int(elapsed.Minutes()), int(elapsed.Seconds())%60)
	diskStr := fmt.Sprintf("%.2f GB", float64(diskBytes)/(1024*1024*1024))
	deltaStr := ""
	if diskDelta >= 1024*1024 {
		deltaStr = fmt.Sprintf(" (+%.1f MB)", float64(diskDelta)/(1024*1024))
	}
	if loc == i18n.ZhCN {
		if cpuPct >= 0 {
			return fmt.Sprintf("[状态] 运行中（%s）· 磁盘占用 %s%s · QEMU CPU %.0f%%", dur, diskStr, deltaStr, cpuPct)
		}
		return fmt.Sprintf("[状态] 运行中（%s）· 磁盘占用 %s%s", dur, diskStr, deltaStr)
	}
	if cpuPct >= 0 {
		return fmt.Sprintf("[state] Running (%s) · disk %s%s · QEMU CPU %.0f%%", dur, diskStr, deltaStr, cpuPct)
	}
	return fmt.Sprintf("[state] Running (%s) · disk %s%s", dur, diskStr, deltaStr)
}

func diskActualBytes(path string) int64 {
	if path == "" {
		return 0
	}
	if du, err := host.InspectDiskUsage(path); err == nil {
		return int64(du.ActualBytes)
	}
	return fileSizeBytes(path)
}

func fileSizeBytes(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func (a *App) emitStartSummary(name string, detail reims.VMDetail, rep host.Report, qmpAddr string) {
	a.mu.Lock()
	loc := a.cfg.Locale
	rtCommit := a.cfg.ActiveRuntime
	pinPCores := a.cfg.AutoPinPCores
	a.mu.Unlock()
	if rtCommit == "" {
		rtCommit = "auto"
	}
	pinStr := vmstart.AffinitySummaryForVM(loc, rep, detail.Directory, pinPCores, detail.CPUs, detail.IsArm64())
	diskCtrl := strings.ToUpper(detail.DiskController)
	if detail.IsArm64() {
		if diskCtrl == "" || diskCtrl == "AHCI" {
			diskCtrl = "VIRTIO"
		}
		if loc == i18n.ZhCN {
			a.emitLog(name, fmt.Sprintf("[启动] 运行时 %s · %d 核 / %s（可用提交内存 %.1f GB）· 图形 %s · 磁盘 %s · 加速 TCG · 核心映射=%s",
				rtCommit, detail.CPUs, detail.Memory, rep.CommitAvailGB, detail.Graphics, diskCtrl, pinStr))
			return
		}
		a.emitLog(name, fmt.Sprintf("[start] runtime %s · %d vCPU / %s (commit free %.1f GB) · graphics %s · disk %s · accel=TCG · affinity=%s",
			rtCommit, detail.CPUs, detail.Memory, rep.CommitAvailGB, detail.Graphics, diskCtrl, pinStr))
		return
	}
	irqMode := "default"
	lowExtra := strings.ToLower(detail.ExtraArgs)
	switch {
	case strings.Contains(lowExtra, "kernel-irqchip=off"):
		irqMode = "off"
	case strings.Contains(lowExtra, "kernel-irqchip=on"):
		irqMode = "on"
	}
	if loc == i18n.ZhCN {
		coldStr := "关闭"
		if qmpAddr != "" {
			coldStr = "开启"
		}
		a.emitLog(name, fmt.Sprintf("[启动] 运行时 %s · %d 核 / %s（可用提交内存 %.1f GB）· 图形 %s · 磁盘 %s · irqchip=%s · 核心映射=%s · Win10冷重启=%s",
			rtCommit, detail.CPUs, detail.Memory, rep.CommitAvailGB, detail.Graphics, diskCtrl, irqMode, pinStr, coldStr))
		return
	}
	coldStr := "off"
	if qmpAddr != "" {
		coldStr = "on"
	}
	a.emitLog(name, fmt.Sprintf("[start] runtime %s · %d vCPU / %s (commit free %.1f GB) · graphics %s · disk %s · irqchip=%s · affinity=%s · Win10-cold-reboot=%s",
		rtCommit, detail.CPUs, detail.Memory, rep.CommitAvailGB, detail.Graphics, diskCtrl, irqMode, pinStr, coldStr))
}

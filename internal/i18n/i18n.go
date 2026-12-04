package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

type Locale string

const (
	ZhCN Locale = "zh-CN"
	EnUS Locale = "en-US"
)

// PluginCatalog holds backend/CLI message overrides contributed by enabled
// locale plugins for a single canonical locale tag.
type PluginCatalog struct {
	Fallback Locale
	Messages map[string]string
}

var (
	pluginCatalogMu sync.RWMutex
	pluginCatalogs  map[Locale]PluginCatalog
)

// SetPluginCatalogs replaces the active backend/CLI plugin translation overlay.
func SetPluginCatalogs(packs map[Locale]PluginCatalog) {
	copied := make(map[Locale]PluginCatalog, len(packs))
	for loc, p := range packs {
		canon, ok := ParseLocale(string(loc))
		if !ok {
			continue
		}
		msgs := make(map[string]string, len(p.Messages))
		for k, v := range p.Messages {
			if k != "" && v != "" {
				msgs[k] = v
			}
		}
		fb := p.Fallback
		if fb != "" {
			if cfb, ok := ParseLocale(string(fb)); ok {
				fb = cfb
			} else {
				fb = ""
			}
		}
		copied[canon] = PluginCatalog{Fallback: fb, Messages: msgs}
	}
	pluginCatalogMu.Lock()
	pluginCatalogs = copied
	pluginCatalogMu.Unlock()
}

// ParseLocale validates and canonicalizes a BCP-47-like locale tag (e.g.
// "zh_CN.UTF-8" -> "zh-CN", "ja_jp" -> "ja-JP", "zh-hant" -> "zh-Hant").
func ParseLocale(raw string) (Locale, bool) {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ReplaceAll(s, "_", "-")
	if len(s) < 2 || len(s) > 35 {
		return "", false
	}
	parts := strings.Split(s, "-")
	if len(parts) == 0 || len(parts) > 4 {
		return "", false
	}
	for i, part := range parts {
		if part == "" || len(part) > 8 {
			return "", false
		}
		for j := 0; j < len(part); j++ {
			c := part[j]
			isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
			isDigit := c >= '0' && c <= '9'
			if i == 0 && !isLetter {
				return "", false
			}
			if !isLetter && !isDigit {
				return "", false
			}
		}
	}
	if len(parts[0]) < 2 || len(parts[0]) > 3 {
		return "", false
	}
	lower := strings.ToLower(strings.Join(parts, "-"))
	switch lower {
	case "zh", "zh-cn", "zh-hans", "zh-hans-cn", "zh-sg":
		return ZhCN, true
	case "en", "en-us":
		return EnUS, true
	}
	out := make([]string, len(parts))
	out[0] = strings.ToLower(parts[0])
	for i := 1; i < len(parts); i++ {
		p := parts[i]
		switch {
		case len(p) == 4 && isAllLetters(p):
			out[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		case len(p) == 2 && isAllLetters(p):
			out[i] = strings.ToUpper(p)
		default:
			out[i] = strings.ToLower(p)
		}
	}
	return Locale(strings.Join(out, "-")), true
}

func isAllLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return len(s) > 0
}

// ResolveLocale preserves any valid canonical BCP-47 locale tag (including
// plugin-provided locales such as "ja-JP" or "zh-TW") and falls back to
// Normalize for empty or invalid input.
func ResolveLocale(raw string) Locale {
	if loc, ok := ParseLocale(raw); ok {
		return loc
	}
	return Normalize(raw)
}

// DefaultFallback returns the built-in fallback locale for any locale tag.
func DefaultFallback(loc Locale) Locale {
	if strings.HasPrefix(strings.ToLower(string(loc)), "zh") {
		return ZhCN
	}
	return EnUS
}

// Normalize maps user or OS locale strings to built-in locales.
func Normalize(raw string) Locale {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(s, "zh"):
		return ZhCN
	case strings.HasPrefix(s, "en"):
		return EnUS
	default:
		return ZhCN
	}
}

var osLocaleFn = detectOSLocale

// Detect returns the preferred locale from REIMS_GO_LANG / LC_ALL / LANG,
// falling back to the OS user locale (zh* -> zh-CN, other non-empty -> en-US),
// and finally zh-CN when undetermined.
func Detect() Locale {
	for _, k := range []string{"REIMS_GO_LANG", "LC_ALL", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return Normalize(v)
		}
	}
	if osLoc := strings.ToLower(strings.TrimSpace(osLocaleFn())); osLoc != "" {
		if strings.HasPrefix(osLoc, "zh") {
			return ZhCN
		}
		return EnUS
	}
	return ZhCN
}

var catalog = map[Locale]map[string]string{
	ZhCN: {
		"doctor.title":               "Reims-Go 宿主机环境体检",
		"doctor.os":                  "操作系统",
		"doctor.cpu":                 "处理器与核心拓扑",
		"doctor.pcores":              "P-Core 性能核",
		"doctor.pcores.detail":       "%d 核，掩码 %s（CPU %v）",
		"doctor.ecores":              "E-Core 能效核",
		"doctor.ecores.detail":       "%d 核（CPU %v）",
		"doctor.ram":                 "宿主机内存",
		"doctor.ram.detail":          "共 %.1f GB / 可用 %.1f GB",
		"doctor.disk":                "数据盘剩余空间",
		"doctor.whpx":                "Windows 虚拟机监控程序平台 (WHPX)",
		"doctor.whpx.ok":             "可用（WinHvPlatform.dll 已就绪，hypervisor 运行中）",
		"doctor.whpx.no_hv":          "已加载 WinHvPlatform.dll，但未检测到虚拟化（请在 BIOS 开启 VT-x/AMD-V）",
		"doctor.whpx.missing":        "未启用（请点击一键启用 HypervisorPlatform 并重启 Windows）",
		"doctor.whpx.unsupported":    "非 Windows 宿主（当前处于跨平台开发模式）",
		"doctor.gpu":                 "Vulkan 显卡列表",
		"doctor.gpu.none":            "未检测到已注册的 Vulkan ICD 显卡驱动",
		"doctor.gpu.recommended":     "推荐",
		"doctor.gpu.compat.supported":   "支持",
		"doctor.gpu.compat.warn":        "已知兼容性风险",
		"doctor.gpu.compat.unsupported": "不支持加速",
		"doctor.gpu.compat.unknown":     "未完成 Vulkan 实测",
		"doctor.gpu.warn.amd_legacy":    "AMD Vega/Polaris 在 Windows 闭源驱动下存在上游已知黑屏/设备丢失问题（%s），建议使用其他独显或在虚拟机设置改用 VMware SVGA",
		"doctor.gpu.warn.amd_rdna2":     "该 AMD 显卡在 Windows 下存在上游已知设备丢失风险（%s），若黑屏/卡死请升级驱动或临时改用 VMware SVGA",
		"doctor.gpu.err.vulkan_too_old": "Vulkan 版本 %s 低于 1.3 最低要求，请更新显卡驱动或改用 VMware SVGA",
		"doctor.gpu.err.missing_ext":    "缺少必需 Vulkan 扩展（%s），请更新显卡驱动或改用 VMware SVGA",
		"doctor.gpu.err.vulkan_cpu":     "软件渲染 Vulkan 实现不满足 vGPU 硬件加速要求，请改用 VMware SVGA",
		"err.gpu_device_lost":        "宿主显卡 Vulkan 设备丢失（ERROR_DEVICE_LOST）。请更新显卡驱动；若为 AMD Vega/Polaris 等受影响显卡，请改用其他独显或在设置中将虚拟显卡切为 VMware SVGA",
		"err.gpu_vulkan_floor":       "宿主显卡不满足 Reims vGPU 的 Vulkan 1.3 硬件要求。请更新显卡驱动，或在设置中将虚拟显卡切为 VMware SVGA（软件渲染）",
		"doctor.runtime":             "便携运行时",
		"doctor.runtime.none":        "尚未安装（运行 reims-go runtime install <压缩包> 导入）",
		"doctor.runtime.active":      "当前激活：%s（%s）",
		"runtime.installed":          "便携运行时已安装：%s -> %s",
		"runtime.activated":          "已切换激活运行时：%s",
		"runtime.removed":            "已删除运行时：%s（%s）",
		"runtime.remove_active":      "不能删除当前正在使用的运行时 %q，请先切换到其他版本",
		"runtime.remove_in_use":      "运行时 %q 正被运行中的虚拟机占用，请先停止相关虚拟机后再删除",
		"runtime.empty":              "尚未安装任何便携运行时。",
		"runtime.not_found":          "未找到运行时 %q",
		"vm.empty":                   "当前没有已创建的虚拟机。",
		"vm.typed":                   "已敲入 %d 个键。",
		"vm.already_running":         "%s 已在运行中",
		"vm.resize.stop_first":       "请先停止 %s 再扩容虚拟磁盘",
		"vm.resize.done":             "%s：虚拟磁盘已扩容 %.0f GB -> %.0f GB\n请在 macOS 终端执行以下命令扩展 APFS 容器：\n  %s",
		"vm.compact.stop_first":      "请先停止 %s 再回收磁盘空间",
		"vm.compact.done":            "%s：磁盘已瘦身 %.2f GB -> %.2f GB（回收 %.2f GB）",
		"vm.install_guide.title":     "macOS 装机步骤（简体中文恢复界面）：",
		"vm.install_guide.step1":     "1. 打开「磁盘工具」，选中「QEMU HARDDISK Media」并点「抹掉」（格式选 APFS）。",
		"vm.install_guide.step2":     "2. 回到「恢复」窗口，选「重新安装 macOS」，装到刚抹掉的磁盘上（中途会自动重启几次）。",
		"vm.install_guide.step3":     "3. 看到「设置助理」后，运行 `reims-go vm eject %s`（或在界面点「退出恢复模式」）移除安装盘，下次启动生效。",
		"vm.arm64_guide.title":       "ARM64 macOS 首次启动说明（TCG 跨架构 + Vulkan vGPU）：",
		"vm.arm64_guide.step1":       "1. 首次启动会运行 Apple Silicon EACS 存储初始化（约 2–6 分钟），完成后自动重启。",
		"vm.arm64_guide.step2":       "2. Reims-Go 会自动执行 `reims-restore finish-eacs` 并再次拉起进入「设置助理」。",
		"vm.arm64_guide.step3":       "3. 若为命令行无窗口启动，首次重置退出后运行 `reims-go vm finish-eacs %s` 再启动即可。",
		"err.runtime_not_installed":  "未找到已激活的便携运行时，请先执行 `reims-go runtime install <归档路径>`",
		"err.runtime_no_arm64":       "当前激活的运行时不含 ARM64 组件（qemu-system-aarch64.exe 与 reims-restore.exe），请在「内核」页更新到支持 ARM64 TCG 的运行时",
		"err.guest_tools_disabled":   "Guest Tools 传输服务已在插件页停用，启用后才能使用剪贴板、共享文件夹与防休眠",
		"err.update_dev_build": "开发版本不支持应用内更新",
		"err.update_none": "已是最新版本",
		"err.update_no_asset": "这个版本没有提供 Windows 程序文件，请到发布页手动下载",
		"err.update_no_sums": "这个版本没有 SHA256SUMS.txt，无法校验下载内容，已停止更新",
		"err.update_not_ready": "请先下载更新",
		"err.update_changed": "已下载的更新文件被改动过，请重新下载",
		"err.update_not_writable": "无法写入 Reims-Go 所在目录（%s），请把程序放到可写的位置，或到发布页手动更新",
		"err.update_relaunch": "新版本已安装，但没能自动重新打开，请手动启动 Reims-Go",
		"err.commit_memory":          "内存不够启动：这台虚拟机要 %.0f GB，Windows 现在只能再分配 %.1f GB。关掉一些程序再试，或在设置里把内存改为 %.0f GB",
		"err.whpx_missing":           "未启用 Windows 虚拟机监控程序平台（WHPX）。在「宿主机」页启用 WHPX 并重启 Windows 后再启动虚拟机",
		"err.whpx_no_hypervisor":     "Windows Hypervisor 虚拟化引擎未激活（与磁盘空间无关）。确认 BIOS 已开启 Intel VT-x / AMD SVM，在「宿主机」页启用 WHPX，以管理员运行 bcdedit /set hypervisorlaunchtype auto，然后重启 Windows",
		"err.whpx_unsupported":       "当前系统不支持 Windows 虚拟机监控程序平台（WHPX），需要 Windows 10 1803 或更高版本",
		"installer.paused":           "已暂停。再次运行 `reims-go installer download %s` 会从中断处继续。",
		"installer.done":             "离线安装包已就绪：macOS %s -> %s",
		"installer.cached.empty":     "还没有下载任何安装包。",
		"installer.cached.total":     "共 %s，位于 %s",
		"installer.partial":          "（未下载完）",
		"runtime.remote.empty":       "当前通道还没有发布运行时（alpha 版需要加 --alpha）。",
		"runtime.remote.downloading": "下载运行时 %s（%s，%s）",
		"runtime.remote.paused":      "已暂停。再次运行同一命令会从中断处继续。",
		"plugin.installed":           "已安装插件 %s@%s（trust=%s，tier=%s）",
		"plugin.needs_approval":      "提示：此插件包含高危权限，启用前请运行：reims-go plugin enable --approve-high-risk %s",
		"plugin.linked":              "已链接本地开发插件 %s@%s -> %s",
		"plugin.enabled":             "已启用 %s",
		"plugin.disabled":            "已停用 %s",
		"plugin.removed":             "已卸载 %s（purge=%v）",
		"plugin.not_found":           "未找到插件 %q",
		"plugin.target_not_found":    "未找到插件或目录 %q",
		"plugin.doctor.errors":       "插件检查发现错误",
		"setup.err.empty":            "请选择数据目录",
		"setup.err.not_abs":          "%s 不是完整路径",
		"setup.err.whole_drive":      "请选择具体文件夹，不要直接选择整个盘符",
		"setup.err.comma":            "目录路径不能包含逗号 ','",
		"setup.err.is_file":          "%s 是文件而不是文件夹",
		"validate.invalid_name":      "名称须以字母或数字开头，仅支持 A-Z、0-9、.、_、-",
		"validate.name_taken":        "已存在名为 %s 的虚拟机",
		"validate.missing_name":      "虚拟机名称不能为空",
		"validate.invalid_cpus":      "虚拟处理器核数须在 1 到 %d 之间",
		"validate.arm64_tcg_cpus":    "ARM64 跨架构模拟（TCG）建议分配 4 核、最高 %d 核；核数过多会导致跨核 TLB 同步与自旋锁竞争加剧，反而卡死在启动界面",
		"validate.invalid_memory":    "分配内存不能小于 2G（如 8G、16G）",
		"validate.memory_exceeds_host": "分配内存 %.0fG 超出宿主安全上限（宿主共 %.1f GB）",
		"validate.memory_exceeds_commit": "分配内存 %.0fG 超出 Windows 提交上限（含页面文件共 %.1f GB）；请设为 %.0fG 或更低",
		"validate.missing_release":   "请选择要离线安装的 macOS 版本",
		"validate.missing_ipsw":      "请选择要恢复的 ARM64 macOS IPSW 版本",
		"validate.ipsw_not_found":    "所选 IPSW 固件文件不存在",
		"validate.arm64_requires_vgpu": "ARM64 虚拟机仅支持 Reims vGPU 硬件图形加速（不支持 VMware SVGA）",
		"validate.invalid_disk_size": "新建磁盘上限不能小于 32G（ARM64 至少 64G，推荐 128G）",
		"validate.disk_not_found":    "所选虚拟磁盘文件不存在",
		"validate.invalid_disk_controller": "磁盘控制器仅支持 nvme、ahci 或 virtio",
		"validate.installer_not_found": "所选安装镜像文件不存在",
		"validate.gpu_icd_not_found": "所选 Vulkan ICD JSON 文件不存在",
		"validate.invalid_resolution": "分辨率格式须为 宽x高（如 1920x1080）",
		"validate.invalid_displays":  "显示器数量须在 1 到 4 之间",
		"validate.invalid_ssh_port":  "SSH 端口须在 0 到 65535 之间",
		"validate.graphics_requires_stop": "切换图形后端前须先关闭虚拟机（需要重建 OpenCore）",
		"validate.eject_before_controller_change": "切换磁盘控制器前须先弹出 macOS 安装盘",
		"validate.invalid_audio_backend": "不支持的音频后端 %q",
		"tray.running.one":           "Reims-Go — 1 台虚拟机运行中",
		"tray.running.many":          "Reims-Go — %d 台虚拟机运行中",
	},
	EnUS: {
		"doctor.title":               "Reims-Go Host Environment Check",
		"doctor.os":                  "Operating System",
		"doctor.cpu":                 "CPU & Core Topology",
		"doctor.pcores":              "P-Cores (Performance)",
		"doctor.pcores.detail":       "%d cores, mask %s (CPUs %v)",
		"doctor.ecores":              "E-Cores (Efficiency)",
		"doctor.ecores.detail":       "%d cores (CPUs %v)",
		"doctor.ram":                 "Host Memory",
		"doctor.ram.detail":          "%.1f GB total / %.1f GB avail",
		"doctor.disk":                "Data Drive Free Space",
		"doctor.whpx":                "Windows Hypervisor Platform (WHPX)",
		"doctor.whpx.ok":             "Ready (WinHvPlatform.dll active, hypervisor running)",
		"doctor.whpx.no_hv":          "WinHvPlatform.dll present, but no hypervisor detected (enable VT-x/AMD-V in BIOS)",
		"doctor.whpx.missing":        "Not enabled (enable Windows Hypervisor Platform and restart Windows)",
		"doctor.whpx.unsupported":    "Non-Windows host (cross-platform dev mode)",
		"doctor.gpu":                 "Vulkan GPUs",
		"doctor.gpu.none":            "No registered Vulkan ICD driver found",
		"doctor.gpu.recommended":     "Recommended",
		"doctor.gpu.compat.supported":   "Supported",
		"doctor.gpu.compat.warn":        "Known compatibility issue",
		"doctor.gpu.compat.unsupported": "Unsupported for vGPU",
		"doctor.gpu.compat.unknown":     "Vulkan capabilities unverified",
		"doctor.gpu.warn.amd_legacy":    "AMD Vega/Polaris on Windows hits known upstream black-screen/device-loss issues (%s); prefer another discrete GPU or switch the VM to VMware SVGA",
		"doctor.gpu.warn.amd_rdna2":     "This AMD GPU hits known Windows device-loss issues upstream (%s); update drivers or switch temporarily to VMware SVGA if it freezes",
		"doctor.gpu.err.vulkan_too_old": "Vulkan %s is below the required 1.3 floor; update your GPU driver or use VMware SVGA",
		"doctor.gpu.err.missing_ext":    "Missing required Vulkan extensions (%s); update your GPU driver or use VMware SVGA",
		"doctor.gpu.err.vulkan_cpu":     "Software Vulkan implementation does not meet the vGPU floor; use VMware SVGA instead",
		"err.gpu_device_lost":        "Host Vulkan GPU device lost (ERROR_DEVICE_LOST). Update GPU drivers; on affected AMD Vega/Polaris GPUs, switch to another discrete GPU or use VMware SVGA in VM Settings",
		"err.gpu_vulkan_floor":       "Host GPU does not meet Reims vGPU's Vulkan 1.3 requirements. Update GPU drivers or switch graphics to VMware SVGA (software rendering) in VM Settings",
		"doctor.runtime":             "Portable Runtime",
		"doctor.runtime.none":        "Not installed (run `reims-go runtime install <archive>`)",
		"doctor.runtime.active":      "Active: %s (%s)",
		"runtime.installed":          "Portable runtime installed: %s -> %s",
		"runtime.activated":          "Active runtime switched to: %s",
		"runtime.removed":            "Removed runtime: %s (%s)",
		"runtime.remove_active":      "cannot remove active runtime %q; switch to another version first",
		"runtime.remove_in_use":      "runtime %q is in use by a running VM; stop the VM and try again",
		"runtime.empty":              "No portable runtimes installed.",
		"runtime.not_found":          "runtime %q not found",
		"vm.empty":                   "No virtual machines found.",
		"vm.typed":                   "Typed %d keys.",
		"vm.already_running":         "%s is already running",
		"vm.resize.stop_first":       "stop %s before resizing its disk",
		"vm.resize.done":             "%s: expanded disk %.0f GB -> %.0f GB\nRun inside macOS Terminal to expand APFS:\n  %s",
		"vm.compact.stop_first":      "stop %s before compacting its disk",
		"vm.compact.done":            "%s: compacted disk %.2f GB -> %.2f GB (reclaimed %.2f GB)",
		"vm.install_guide.title":     "macOS Setup Steps (Recovery UI):",
		"vm.install_guide.step1":     "1. Open 'Disk Utility', select 'QEMU HARDDISK Media', and Erase as APFS.",
		"vm.install_guide.step2":     "2. Back in the Recovery window, choose 'Reinstall macOS' and install onto the disk you erased (it restarts a few times).",
		"vm.install_guide.step3":     "3. When Setup Assistant appears, run `reims-go vm eject %s` (or click 'Exit recovery mode') to remove the installer at next start.",
		"vm.arm64_guide.title":       "ARM64 macOS First Boot (TCG Cross-Arch + Vulkan vGPU):",
		"vm.arm64_guide.step1":       "1. First boot runs Apple Silicon EACS Data volume initialization (~2–6 min under TCG) and resets.",
		"vm.arm64_guide.step2":       "2. Reims-Go automatically runs `reims-restore finish-eacs` and restarts straight into Setup Assistant.",
		"vm.arm64_guide.step3":       "3. For headless CLI starts, run `reims-go vm finish-eacs %s` after the first-boot reset, then start again.",
		"err.runtime_not_installed":  "no active portable runtime found; run `reims-go runtime install <archive>` first",
		"err.runtime_no_arm64":       "active runtime does not include ARM64 TCG components (qemu-system-aarch64.exe and reims-restore.exe); install an ARM64-capable runtime on the Engine page",
		"err.guest_tools_disabled":   "Guest Tools Transport is turned off on the Plugins page; turn it on to use clipboard, shared folders and keep-awake",
		"err.update_dev_build": "In-app update is disabled in development builds",
		"err.update_none": "Already up to date",
		"err.update_no_asset": "This release has no Windows executable; download it from the release page",
		"err.update_no_sums": "This release has no SHA256SUMS.txt to verify the download against; update stopped",
		"err.update_not_ready": "Download the update first",
		"err.update_changed": "The downloaded update changed on disk; download it again",
		"err.update_not_writable": "Can't write to the folder Reims-Go runs from (%s); move it somewhere writable, or update from the release page",
		"err.update_relaunch": "The new version is installed but didn't reopen; start Reims-Go again",
		"err.commit_memory":          "Not enough memory to start: this VM needs %.0f GB and Windows can commit only %.1f GB more. Close some programs, or set its memory to %.0f GB",
		"err.whpx_missing":           "Windows Hypervisor Platform (WHPX) is not enabled. Enable WHPX on the Host page and restart Windows before starting the VM",
		"err.whpx_no_hypervisor":     "Windows Hypervisor is not active (unrelated to disk space). Ensure Intel VT-x / AMD SVM is enabled in BIOS, enable WHPX on the Host page, run `bcdedit /set hypervisorlaunchtype auto` as Administrator, and restart Windows",
		"err.whpx_unsupported":       "Windows Hypervisor Platform (WHPX) is not supported on this OS; Windows 10 1803 or newer is required",
		"installer.paused":           "Paused. Run `reims-go installer download %s` again to continue where it stopped.",
		"installer.done":             "Offline installer ready: macOS %s -> %s",
		"installer.cached.empty":     "No installers downloaded yet.",
		"installer.cached.total":     "%s in %s",
		"installer.partial":          "(partly downloaded)",
		"runtime.remote.empty":       "No runtime is published on this channel yet (add --alpha for alpha builds).",
		"runtime.remote.downloading": "Downloading runtime %s (%s, %s)",
		"runtime.remote.paused":      "Paused. Run the same command again to continue where it stopped.",
		"plugin.installed":           "Installed %s@%s (trust=%s, tier=%s)",
		"plugin.needs_approval":      "Note: plugin requires high-risk permission approval; run: reims-go plugin enable --approve-high-risk %s",
		"plugin.linked":              "Linked dev plugin %s@%s -> %s",
		"plugin.enabled":             "Enabled %s",
		"plugin.disabled":            "Disabled %s",
		"plugin.removed":             "Removed %s (purge=%v)",
		"plugin.not_found":           "plugin %q not found",
		"plugin.target_not_found":    "plugin or directory %q not found",
		"plugin.doctor.errors":       "plugin doctor found errors",
		"setup.err.empty":            "choose a folder",
		"setup.err.not_abs":          "%s is not a full path",
		"setup.err.whole_drive":      "choose a folder, not a whole drive",
		"setup.err.comma":            "the folder path can't contain ','",
		"setup.err.is_file":          "%s is a file",
		"validate.invalid_name":      "VM name must start with a letter/digit and use only A-Z, 0-9, ., _, -",
		"validate.name_taken":        "A VM named %s already exists",
		"validate.missing_name":      "VM name is required",
		"validate.invalid_cpus":      "vCPUs must be between 1 and %d",
		"validate.arm64_tcg_cpus":    "ARM64 cross-arch emulation (TCG) works best at 4 vCPUs (max %d on this host); more vCPUs cause severe cross-core TLB/spinlock stalls during boot",
		"validate.invalid_memory":    "Memory must be at least 2G (e.g. 8G, 16G)",
		"validate.memory_exceeds_host": "Memory %.0fG exceeds safe host limit (host total %.1f GB)",
		"validate.memory_exceeds_commit": "Memory %.0fG can't fit in Windows' commit limit (%.1f GB including the page file); choose %.0fG or less",
		"validate.missing_release":   "Choose the macOS release to install offline",
		"validate.missing_ipsw":      "Choose an ARM64 macOS IPSW release to restore",
		"validate.ipsw_not_found":    "Selected IPSW firmware file does not exist",
		"validate.arm64_requires_vgpu": "ARM64 VMs require Reims vGPU graphics (VMware SVGA is not supported)",
		"validate.invalid_disk_size": "New disk size must be at least 32G (64G minimum for ARM64, recommended 128G)",
		"validate.disk_not_found":    "Selected disk image file does not exist",
		"validate.invalid_disk_controller": "Disk controller must be nvme, ahci, or virtio",
		"validate.installer_not_found": "Selected installer image file does not exist",
		"validate.gpu_icd_not_found": "Selected Vulkan ICD JSON file does not exist",
		"validate.invalid_resolution": "Resolution must match WIDTHxHEIGHT (e.g. 1920x1080)",
		"validate.invalid_displays":  "Displays must be between 1 and 4",
		"validate.invalid_ssh_port":  "SSH port must be 0..65535",
		"validate.graphics_requires_stop": "Stop the VM before switching graphics type (OpenCore must be rebuilt)",
		"validate.eject_before_controller_change": "Eject the macOS installer before changing disk controller",
		"validate.invalid_audio_backend": "Unsupported audio backend %q",
		"tray.running.one":           "Reims-Go — 1 VM running",
		"tray.running.many":          "Reims-Go — %d VMs running",
	},
}

// T looks up a localized template and formats optional args.
func T(loc Locale, key string, args ...any) string {
	canon := ResolveLocale(string(loc))
	tmpl := lookupTemplate(canon, key)
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}

func lookupTemplate(loc Locale, key string) string {
	pluginCatalogMu.RLock()
	pPack, hasPlugin := pluginCatalogs[loc]
	var pFallback PluginCatalog
	fb := DefaultFallback(loc)
	if hasPlugin && pPack.Fallback != "" {
		fb = pPack.Fallback
	}
	if pPack.Messages != nil {
		if v, ok := pPack.Messages[key]; ok {
			pluginCatalogMu.RUnlock()
			return v
		}
	}
	if fb != loc {
		pFallback = pluginCatalogs[fb]
	}
	pluginCatalogMu.RUnlock()

	if table, ok := catalog[loc]; ok {
		if v, ok := table[key]; ok {
			return v
		}
	}
	if pFallback.Messages != nil {
		if v, ok := pFallback.Messages[key]; ok {
			return v
		}
	}
	if table, ok := catalog[fb]; ok {
		if v, ok := table[key]; ok {
			return v
		}
	}
	if v, ok := catalog[EnUS][key]; ok {
		return v
	}
	return key
}

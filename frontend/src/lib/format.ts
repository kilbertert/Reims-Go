import { I18nKey, t } from '../i18n'
import { DisplayPreset, GPUInfo, HostReport, Locale, VMDetail } from '../types'

// Human-readable values for the main view (docs/design-guidelines.md §7.1).
// Raw values stay available under "Technical details".

const MEMORY_CHOICES = [4, 6, 8, 12, 16, 24, 32, 48, 64]

/**
 * Largest offered memory size that fits in 60% of physical RAM and in the
 * commit memory free now, minus VM overhead (1 GB WHPX / 3 GB ARM64 TCG) and
 * 2 GB for the host. Mirrors host.RecommendedMemoryGBForVM (internal/host/memory.go).
 */
export function recommendedMemoryGB(host: HostReport, isArm64 = false): number {
  const margin = isArm64 ? 5 : 3
  let limit = host.total_ram_gb * 0.6
  if (host.commit_avail_gb > 0) limit = Math.min(limit, host.commit_avail_gb - margin)
  return MEMORY_CHOICES.reduce((best, m) => (m <= limit ? m : best), MEMORY_CHOICES[0])
}

/** Memory sizes offered as quick picks, in GB. */
export const MEMORY_MARKS = MEMORY_CHOICES

/**
 * Largest memory size in GB that still fits the same limits
 * recommendedMemoryGB applies; above it the settings slider turns amber.
 */
export function memorySafeLimitGB(host: HostReport, isArm64 = false): number {
  const margin = isArm64 ? 5 : 3
  let limit = host.total_ram_gb * 0.6
  if (host.commit_avail_gb > 0) limit = Math.min(limit, host.commit_avail_gb - margin)
  return Math.max(Math.floor(limit), recommendedMemoryGB(host, isArm64))
}

/** vCPU count suggested for a new x86-64 WHPX VM; same rule as the create wizard. */
export function recommendedCPUs(host: HostReport): number {
  const rec = host.logical_cpus >= 12 ? 8 : 4
  return host.logical_cpus > 0 ? Math.min(rec, host.logical_cpus) : rec
}

/**
 * Recommended vCPU count for an ARM64 cross-arch TCG VM. Upstream reims-vgpu
 * runs ARM64 TCG at 4 vCPUs; more vCPUs increase cross-core TLB/spinlock overhead.
 */
export function recommendedArm64CPUs(host: HostReport): number {
  return Math.min(4, recommendedCPUs(host))
}

/**
 * Maximum responsive vCPU count for an ARM64 cross-arch TCG VM on this host.
 * Mirrors host.MaxArm64TCGCPUs (internal/host/optimizations.go).
 */
export function maxArm64CPUs(host: HostReport): number {
  let limit = 6
  if (host.has_hybrid_cores && host.p_core_count > 0) {
    limit = Math.min(limit, Math.max(4, host.p_core_count - 1))
  }
  if (host.logical_cpus > 0 && limit > host.logical_cpus) {
    limit = host.logical_cpus
  }
  return Math.max(limit, 1)
}

/** "16G" / "16384M" / "16GiB" → 16. Null when the shape is unknown. */
export function parseMemoryGB(raw: string | undefined): number | null {
  const m = /^\s*(\d+(?:\.\d+)?)\s*([KMGT])?(?:i?B)?\s*$/i.exec(raw ?? '')
  if (!m) return null
  const n = Number(m[1])
  const unit = (m[2] ?? 'M').toUpperCase()
  return unit === 'T' ? n * 1024 : unit === 'G' ? n : unit === 'M' ? n / 1024 : n / 1024 / 1024
}

/** "16G" / "16384M" / "16GiB" → "16 GB". Unknown shapes pass through. */
export function formatMemory(raw: string): string {
  const gb = parseMemoryGB(raw)
  if (gb === null) return raw
  const rounded = gb >= 10 ? Math.round(gb) : Math.round(gb * 10) / 10
  return `${rounded} GB`
}

export function controllerLabel(raw: string): string {
  switch ((raw ?? '').toLowerCase()) {
    case 'ahci': case 'sata': return 'SATA'
    case 'nvme': return 'NVMe'
    case 'virtio': return 'VirtIO'
    default: return raw ? raw.toUpperCase() : '—'
  }
}

const normPath = (s: string) => s.replace(/\//g, '\\').toLowerCase()

export function gpuKey(g: GPUInfo, idx = 0): string {
  const pci = g.vendor_id && g.device_id ? `${g.vendor_id}:${g.device_id}` : ''
  return `${pci}|${normPath(g.vulkan_icd || '')}|${g.name}|${idx}`
}

export function sameGPU(a?: GPUInfo, b?: GPUInfo): boolean {
  if (!a || !b) return false
  if (a.vendor_id && a.device_id && b.vendor_id && b.device_id) {
    return a.vendor_id === b.vendor_id && a.device_id === b.device_id
  }
  return !!a.vulkan_icd && normPath(a.vulkan_icd) === normPath(b.vulkan_icd) && a.name === b.name
}

/** Stable `--gpu` value for a GPU: its ICD path when unique, else its name (for shared AMD ICDs). */
export function gpuOptionValue(g: GPUInfo, all: GPUInfo[]): string {
  if (g.vulkan_icd) {
    const target = normPath(g.vulkan_icd)
    const shared = all.filter((o) => o.vulkan_icd && normPath(o.vulkan_icd) === target).length > 1
    if (!shared) return g.vulkan_icd
  }
  return g.name
}

export function findGPU(host: HostReport, value: string | undefined): GPUInfo | undefined {
  if (!value || value === 'auto') return host.recommended_gpu
  const norm = normPath(value)
  return (host.gpus ?? []).find(
    (g) => (g.vulkan_icd && normPath(g.vulkan_icd) === norm) || g.name.toLowerCase() === value.toLowerCase(),
  )
}

export function gpuMetaLine(g: GPUInfo): string {
  const parts: string[] = []
  if (g.vendor_id && g.device_id) parts.push(`${g.vendor_id}:${g.device_id}`)
  if (g.vulkan_version) parts.push(`Vulkan ${g.vulkan_version}`)
  if (g.driver_version) parts.push(g.driver_version)
  return parts.join(' · ')
}

export function gpuCompatHint(locale: Locale, g?: GPUInfo): string {
  if (!g) return ''
  switch (g.compat_code) {
    case 'amd_legacy_win_driver':
      return t(locale, 'gpuWarnAmdLegacy', { ref: g.compat_detail || 'steelbrain/reims-vgpu#181' })
    case 'amd_rdna2_device_lost':
      return t(locale, 'gpuWarnAmdRdna2', { ref: g.compat_detail || 'steelbrain/reims-vgpu#173' })
    case 'vulkan_too_old':
      return t(locale, 'gpuErrVulkanTooOld', { ver: g.compat_detail || g.vulkan_version || '?' })
    case 'vulkan_missing_extensions':
      return t(locale, 'gpuErrMissingExt', { ext: g.compat_detail || '' })
    case 'vulkan_cpu':
      return t(locale, 'gpuErrVulkanCpu')
    default:
      return ''
  }
}

/** Drop vendor boilerplate: "NVIDIA GeForce RTX 4070 Ti" → "RTX 4070 Ti". */
export function shortGPUName(name: string): string {
  return name
    .replace(/^NVIDIA\s+(GeForce\s+)?/i, '')
    .replace(/^AMD\s+(Radeon\s+)?(?=RX|Pro)/i, 'Radeon ')
    .replace(/^Intel\(R\)\s+/i, 'Intel ')
    .trim()
}

/** "1920x1080" → "1080p"; non-16:9 sizes keep "W×H". */
export function resolutionLabel(raw: string): string {
  const m = /^(\d+)\s*[x×]\s*(\d+)$/i.exec(raw ?? '')
  if (!m) return raw
  const w = Number(m[1]), h = Number(m[2])
  return Math.abs(w / h - 16 / 9) < 0.01 ? `${h}p` : `${w}×${h}`
}

/** A `gpu` value ("auto" or a Vulkan ICD path) as the card's short name, e.g. "RTX 4070 Ti". */
export function gpuLabel(locale: Locale, icd: string | undefined, host: HostReport): string {
  if (!icd || icd === 'auto') {
    return host.recommended_gpu ? shortGPUName(host.recommended_gpu.name) : t(locale, 'gpuAuto')
  }
  const found = findGPU(host, icd)
  return found ? shortGPUName(found.name) : t(locale, 'gpuAuto')
}

export function graphicsLabel(locale: Locale, d: VMDetail, host: HostReport): string {
  if (d.graphics && d.graphics !== 'reims-vgpu') return t(locale, 'softwareGraphics')
  const gpu = gpuLabel(locale, d.gpu, host)
  const res = resolutionLabel(d.resolution)
  const screens = d.displays > 1 ? `${d.displays} × ${res}` : res
  return res ? `${gpu} · ${screens}` : gpu
}

export function sshCommand(port: number): string {
  return `ssh -p ${port} 127.0.0.1`
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let v = bytes
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  const digits = v >= 100 || i === 0 ? 0 : v >= 10 ? 1 : 2
  return `${v.toFixed(digits)} ${units[i]}`
}

/** Compact "54 / 128 GB" when both are gigabytes, falling back to full units. */
export function formatDiskUsage(actual: number, virtual: number): string {
  const GiB = 1024 ** 3
  if (actual >= GiB && virtual >= GiB && virtual < 1024 * GiB) {
    const a = actual / GiB
    const v = virtual / GiB
    const aStr = a >= 10 ? Math.round(a).toString() : a.toFixed(1)
    const vStr = Math.round(v).toString()
    return `${aStr} / ${vStr} GB`
  }
  return `${formatBytes(actual)} / ${formatBytes(virtual)}`
}

export function formatUptime(sec: number, locale: Locale): string {
  if (!sec || sec <= 0) return '—'
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  if (locale.toLowerCase().startsWith('zh')) {
    if (h > 0) return `${h}小时 ${m}分`
    if (m > 0) return `${m}分 ${s}秒`
    return `${s}秒`
  }
  if (h > 0) return `${h}h ${m}m`
  if (m > 0) return `${m}m ${s}s`
  return `${s}s`
}

// Used only when the host report has no presets: with nothing known about the
// screen, no size can be called HiDPI (internal/host/display.go).
const DEFAULT_DISPLAY_PRESETS: DisplayPreset[] = [
  { resolution: '1920x1080', label: '1920 × 1080', hidpi: false, recommended: true },
  { resolution: '2560x1440', label: '2560 × 1440', hidpi: false },
  { resolution: '2880x1800', label: '2880 × 1800', hidpi: false },
]

type Tr = (k: I18nKey, v?: Record<string, string | number>) => string

// The resolution row's description: the main display and its scaling.
export function hostDisplayDesc(host: HostReport, tr: Tr): string | undefined {
  const d = host.primary_display
  if (!d) return undefined
  return tr('hostDisplayHint', { w: d.width, h: d.height, scale: d.scale_pct || 100 })
}

// How to get a HiDPI (sharp-text) macOS desktop when no window size gives
// one on this screen; undefined when one does.
export function hostDisplayAdvice(host: HostReport, tr: Tr): string | undefined {
  const tip: Record<string, I18nKey> = {
    fullscreen: 'hidpiTipFullscreen',
    scale: 'hidpiTipScale',
    unavailable: 'hidpiTipUnavailable',
  }
  const key = host.hidpi_advice ? tip[host.hidpi_advice] : undefined
  return key ? tr(key) : undefined
}

// "Looks like" size of a HiDPI preset: macOS draws it at half each way.
export function hidpiLooksLike(resolution: string, tr: Tr): string | undefined {
  const m = /^(\d+)\s*[x×]\s*(\d+)$/i.exec(resolution)
  return m ? tr('resLooksLike', { w: Math.round(Number(m[1]) / 2), h: Math.round(Number(m[2]) / 2) }) : undefined
}

export function recommendedDisplayPresets(host: HostReport): DisplayPreset[] {
  if (host.display_presets && host.display_presets.length > 0) {
    return host.display_presets
  }
  return DEFAULT_DISPLAY_PRESETS
}

export function recommendedResolution(host: HostReport): string {
  if (host.recommended_resolution) return host.recommended_resolution
  const rec = recommendedDisplayPresets(host).find((p) => p.recommended)
  return rec?.resolution ?? '1920x1080'
}

export interface GuestLangPreset {
  value: string
  zh: string
  en: string
}

export const GUEST_LANG_PRESETS: GuestLangPreset[] = [
  { value: 'zh-Hans:0', zh: '简体中文（美式键盘，推荐）', en: 'Simplified Chinese (US Keyboard)' },
  { value: 'zh-Hans:252', zh: '简体中文（拼音键盘）', en: 'Simplified Chinese (Pinyin)' },
  { value: 'zh-Hant:0', zh: '繁體中文（美式键盘）', en: 'Traditional Chinese (US Keyboard)' },
  { value: 'en-US:0', zh: 'English (US)', en: 'English (US)' },
  { value: 'ja-JP:0', zh: '日本語（美式键盘）', en: 'Japanese (US Keyboard)' },
  { value: 'ko-KR:0', zh: '한국어（美式键盘）', en: 'Korean (US Keyboard)' },
]

export function defaultGuestLang(locale: Locale): string {
  const l = locale.toLowerCase()
  if (l === 'zh-tw' || l === 'zh-hk' || l === 'zh-mo' || l.startsWith('zh-hant')) return 'zh-Hant:0'
  if (l.startsWith('zh')) return 'zh-Hans:0'
  if (l.startsWith('ja')) return 'ja-JP:0'
  if (l.startsWith('ko')) return 'ko-KR:0'
  return 'en-US:0'
}

export function guestLangLabel(locale: Locale, code: string | undefined): string {
  if (!code) return defaultGuestLang(locale)
  const hit = GUEST_LANG_PRESETS.find((p) => p.value === code)
  if (hit) return locale.toLowerCase().startsWith('zh') ? hit.zh : hit.en
  return code
}

/**
 * Split "简体中文（美式键盘，推荐）" / "Simplified Chinese (US Keyboard)" into a
 * pop-up label and its grey detail, so the menu reads like macOS.
 */
export function splitLangLabel(value: string, text: string): { value: string; label: string; detail?: string } {
  const m = /^(.*?)\s*[（(](.*)[）)]\s*$/.exec(text)
  return m ? { value, label: m[1], detail: m[2] } : { value, label: text }
}

/**
 * A change saved while the VM runs, as the user would say it:
 * `memory 8G→16G` becomes "内存 8 GB → 16 GB". Field names come from
 * PendingChange in internal/app/app.go.
 */
export function pendingChangeText(locale: Locale, p: { field: string; from: string; to: string }, host: HostReport): string {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const bool = (v: string) => tr(v === 'true' ? 'on' : 'off')
  const lang = (v: string) => splitLangLabel('', guestLangLabel(locale, v)).label
  const fields: Record<string, { label: I18nKey; fmt: (v: string) => string }> = {
    cpus: { label: 'factCPU', fmt: (v) => tr('cores', { n: v }) },
    memory: { label: 'factMemory', fmt: formatMemory },
    resolution: { label: 'resolution', fmt: resolutionLabel },
    gpu: { label: 'factGraphics', fmt: (v) => gpuLabel(locale, v, host) },
    displays: { label: 'displays', fmt: (v) => v },
    borderless: { label: 'borderless', fmt: bool },
    audio: { label: 'fieldAudio', fmt: bool },
    audio_backend: { label: 'fieldAudio', fmt: (v) => v },
    guest_lang: { label: 'specLang', fmt: lang },
  }
  const f = fields[p.field]
  if (!f) return `${p.field} ${p.from} → ${p.to}`
  return `${tr(f.label)} ${f.fmt(p.from)} → ${f.fmt(p.to)}`
}

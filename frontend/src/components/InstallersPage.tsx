import { AlertTriangle, Check, ChevronDown, Download, LoaderCircle, Pause, Plus, RefreshCw, Trash } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { macOSMajor } from '../lib/macosRelease'
import { taskDetail } from '../lib/tasks'
import { CachedInstaller, HostReport, Locale, Release, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { Segmented } from '../ui/settings'
import { api } from '../wails'
import { VersionArt } from './VersionArt'

interface Props {
  locale: Locale
  host: HostReport
  tasks: Task[]
  onCreateWithInstaller: (item: CachedInstaller) => void
  onError: (title: string, e: unknown) => void
  onToast: (title: string) => void
}

const gb = (b: number) => (b >= 1e9 ? `${(b / 1e9).toFixed(1)} GB` : `${Math.max(1, Math.ceil(b / 1e6))} MB`)

// reims-util creates the whole image as soon as a download starts (19.7 GB for an
// 18.4 GB release, measured 2026-11-28): reserve 10% over the release size.
const needBytes = (r: Release) => r.size * 1.1

type ReleaseGroup = { key: string; title: string; major: number | null; releases: Release[] }

/** Newest point release first, one card per macOS major version. */
function groupReleases(releases: Release[]): ReleaseGroup[] {
  const groups = new Map<string, ReleaseGroup>()
  for (const release of releases) {
    const major = macOSMajor(release.version, release.title)
    const key = major === null ? release.title : String(major)
    const group = groups.get(key) ?? { key, title: release.title, major, releases: [] }
    group.releases.push(release)
    groups.set(key, group)
  }
  return [...groups.values()]
    .map((group) => ({ ...group, releases: group.releases.sort((a, b) => b.version.localeCompare(a.version, undefined, { numeric: true })) }))
    .sort((a, b) => (b.major ?? -1) - (a.major ?? -1) || a.title.localeCompare(b.title))
}

/** Offline installers (roadmap M2.2): what is downloaded, and Apple's releases to download. */
export const InstallersPage: React.FC<Props> = ({ locale, host, tasks, onCreateWithInstaller, onError, onToast }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [tab, setTab] = useState<'x86_64' | 'arm64'>('x86_64')
  const [cached, setCached] = useState<CachedInstaller[] | null>(null)
  const [releases, setReleases] = useState<Release[] | null>(null)
  const [releasesErr, setReleasesErr] = useState('')
  const [ipswReleases, setIpswReleases] = useState<Release[] | null>(null)
  const [ipswErr, setIpswErr] = useState('')
  const [confirmDelete, setConfirmDelete] = useState('')

  const downloads = tasks.filter((x) => x.kind === 'installer-download' || x.kind === 'ipsw-download')
  const runningFor = (kind: 'offline' | 'ipsw', version: string) =>
    downloads.find((x) => x.status === 'running' && x.kind === (kind === 'ipsw' ? 'ipsw-download' : 'installer-download') && x.subject === version)
  const finishedCount = downloads.filter((x) => x.status !== 'running').length

  const loadCached = () => api.ListInstallers().then((l) => setCached(l ?? [])).catch((e) => onError(tr('failGeneric'), e))
  const loadReleases = () => {
    setReleases(null)
    setReleasesErr('')
    api.ListOfflineReleases()
      .then((l) => setReleases(l ?? []))
      .catch((e) => setReleasesErr(String(e).replace(/^Error:\s*/, '')))
  }
  const loadIpswReleases = () => {
    setIpswReleases(null)
    setIpswErr('')
    api.ListIPSWReleases()
      .then((l) => setIpswReleases(l ?? []))
      .catch((e) => setIpswErr(String(e).replace(/^Error:\s*/, '')))
  }
  useEffect(() => { loadReleases() }, [])
  useEffect(() => {
    if (tab === 'arm64' && ipswReleases === null && !ipswErr) loadIpswReleases()
  }, [tab])
  // Refresh the downloaded list whenever a download starts or ends.
  useEffect(() => { loadCached() }, [finishedCount, downloads.length])

  const activeKind: 'offline' | 'ipsw' = tab === 'arm64' ? 'ipsw' : 'offline'
  const activeReleases = tab === 'arm64' ? ipswReleases : releases
  const activeErr = tab === 'arm64' ? ipswErr : releasesErr
  const reloadActive = () => (tab === 'arm64' ? loadIpswReleases() : loadReleases())

  const downloaded = (kind: 'offline' | 'ipsw', version: string) =>
    (cached ?? []).find((c) => c.kind === kind && !c.partial && c.version === version)
  const partial = (kind: 'offline' | 'ipsw', version: string) =>
    (cached ?? []).some((c) => c.kind === kind && c.partial && c.version === version)

  const download = (kind: 'offline' | 'ipsw', version: string) => {
    const p = kind === 'ipsw' ? api.DownloadIPSW(version) : api.DownloadInstaller(version)
    p.catch((e) => onError(tr('failDownload'), e))
  }

  const remove = async (name: string) => {
    if (confirmDelete !== name) { setConfirmDelete(name); return }
    setConfirmDelete('')
    try {
      await api.DeleteInstaller(name)
      onToast(tr('toastDeleted', { name }))
      loadCached()
    } catch (e) {
      onError(tr('failDelete'), e)
    }
  }

  const progress = (task: Task) => (
    <span className="task-inline row-sub">
      <LoaderCircle size={14} className="spin" aria-hidden="true" />
      {task.percent >= 0 && (
        <span className="progress" aria-hidden="true">
          <span className="progress-fill" style={{ transform: `scaleX(${Math.max(0, Math.min(1, task.percent / 100))})` }} />
        </span>
      )}
      <span>{task.percent >= 0 ? `${Math.floor(task.percent)}%` : ''} {taskDetail(task)}</span>
    </span>
  )

  const skeleton = (rows: number, label?: string) => (
    <div className="skeleton-list" role="status" aria-label={label}>
      {Array.from({ length: rows }).map((_, i) => (
        <div className="skeleton-row" key={i} aria-hidden="true">
          <div className="skeleton-stack">
            <div className="skeleton-bar w-title" />
            <div className="skeleton-bar w-sub" />
          </div>
          <div className="skeleton-bar w-btn" />
        </div>
      ))}
    </div>
  )

  const spaceShort = (r: Release) =>
    r.size > 0 && !downloaded(activeKind, r.version) && !runningFor(activeKind, r.version) && host.free_disk_gb > 0 && host.free_disk_gb * 1e9 < needBytes(r)

  const releaseAction = (r: Release) => {
    const task = runningFor(activeKind, r.version)
    if (task) return <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => api.CancelTask(task.id)} />
    const item = downloaded(activeKind, r.version)
    if (item) {
      return (
        <Button variant="primary" icon={<Plus size={14} />} onClick={() => onCreateWithInstaller(item)}>
          {tr('installersCreateVM')}
        </Button>
      )
    }
    return (
      <Button icon={<Download size={14} />} disabled={spaceShort(r)} onClick={() => download(activeKind, r.version)}>
        {partial(activeKind, r.version) ? tr('installersResume') : tr('installersDownload')}
      </Button>
    )
  }

  const releaseMeta = (r: Release) => (
    <div className="row-sub">
      {[r.build, r.posted, r.size > 0 ? gb(r.size) : ''].filter(Boolean).join(' · ')}
      {spaceShort(r) && <span className="warn-text"> · {tr('installersNoSpace', { need: Math.ceil(needBytes(r) / 1e9), free: host.free_disk_gb.toFixed(0) })}</span>}
    </div>
  )

  const groups = groupReleases(activeReleases ?? [])
  const showDownloaded = cached === null || cached.length > 0 || downloads.length > 0

  return (
    <div className="page installers-page">
      <header className="page-head">
        <div className="page-title installers-page-title">
          <h1>{tr('installersTitle')}</h1>
          <span>{tr('installersHint')}</span>
        </div>
        <div className="actions">
          <IconButton label={tr('refresh')} icon={<RefreshCw size={16} />} onClick={() => { loadCached(); reloadActive() }} />
        </div>
      </header>

      {showDownloaded && (
        <section className="section">
          <div className="section-title">
            <span>{tr('installersDownloaded')}</span>
            {cached && cached.length > 0 && <span className="section-count">{cached.length}</span>}
          </div>
          {cached === null || (cached.length === 0 && downloads.length > 0) ? (
            skeleton(1, tr('installersDownloaded'))
          ) : (
            <div className="list installer-list">
              {cached.map((c) => {
                const taskKind: 'offline' | 'ipsw' = c.kind === 'ipsw' ? 'ipsw' : 'offline'
                const task = c.version ? runningFor(taskKind, c.version) : undefined
                const title = c.title ?? c.name
                return (
                  <div className="row installer-row" key={c.name} title={c.name}>
                    <span className="installer-art">
                      <VersionArt shape="tile" major={macOSMajor(c.version, title)} name={title} />
                    </span>
                    <div className="row-main">
                      <div className="row-title">
                        <span>{title} {c.version}</span>
                        {c.kind === 'offline' && !c.partial && <span className="badge badge-ok">{tr('installersKindOffline')}</span>}
                        {c.kind === 'online' && !c.partial && <span className="badge">{tr('installersKindOnline')}</span>}
                        {c.kind === 'ipsw' && !c.partial && <span className="badge badge-accent">{tr('installersKindIPSW')}</span>}
                        {c.partial && !task && <span className="badge badge-warn">{tr('installersPartial')}</span>}
                      </div>
                      {task ? progress(task) : (
                        <div className="row-sub">{gb(c.bytes)}{c.build ? ` · ${c.build}` : ''}</div>
                      )}
                    </div>
                    <div className="row-right">
                      {task ? (
                        <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => api.CancelTask(task.id)} />
                      ) : (
                        <>
                          {!c.partial && (c.kind === 'offline' || c.kind === 'online' || c.kind === 'ipsw') && (
                            <Button variant={c.kind === 'offline' || c.kind === 'ipsw' ? 'primary' : 'secondary'} icon={<Plus size={14} />} onClick={() => onCreateWithInstaller(c)}>
                              {tr('installersCreateVM')}
                            </Button>
                          )}
                          {c.partial && (c.kind === 'offline' || c.kind === 'ipsw') && c.version && (
                            <Button icon={<Download size={14} />} onClick={() => download(taskKind, c.version!)}>{tr('installersResume')}</Button>
                          )}
                          {confirmDelete === c.name ? (
                            <Button variant="danger" onClick={() => remove(c.name)}>{tr('installersDeleteConfirm')}</Button>
                          ) : (
                            <IconButton label={tr('installersDelete')} icon={<Trash size={15} />} onClick={() => remove(c.name)} />
                          )}
                        </>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </section>
      )}

      <section className="section">
        <div className="section-title">
          <span>{tr('installersAvailable')}</span>
          <Segmented
            label={tr('archLabel')}
            value={tab}
            onChange={setTab}
            options={[
              { value: 'x86_64' as const, label: tr('installersTabX64') },
              { value: 'arm64' as const, label: tr('installersTabArm64') },
            ]}
          />
        </div>
        {activeErr ? (
          <div className="notice notice-error" role="alert">
            <span className="notice-main">
              <AlertTriangle size={15} className="notice-icon" aria-hidden="true" />
              <span>{tr(tab === 'arm64' ? 'ipswListFailedDetail' : 'offlineListFailedDetail', { err: activeErr })}</span>
            </span>
            <Button onClick={reloadActive}>{tr('installersRetry')}</Button>
          </div>
        ) : activeReleases === null ? (
          <>
            {skeleton(2, tr(tab === 'arm64' ? 'ipswLoading' : 'offlineLoading'))}
            <span className="hint">{tr(tab === 'arm64' ? 'ipswLoading' : 'offlineLoading')}</span>
          </>
        ) : (
          <div className="release-list">
            {groups.map((group, groupIndex) => {
              const [latest, ...older] = group.releases
              const task = runningFor(activeKind, latest.version)
              return (
                <article className="release-card" key={group.key}>
                  <div className="release-latest">
                    <span className="release-art">
                      <VersionArt shape="tile" major={group.major} name={group.title} />
                    </span>
                    <div className="release-copy">
                      <div className="row-title release-title">
                        <span>{latest.title}</span>
                        <strong>{latest.version}</strong>
                        {groupIndex === 0 && <span className="badge badge-accent">{tr('installersLatest')}</span>}
                        {downloaded(activeKind, latest.version) && <Check size={15} className="ok-text" aria-label={tr('offlineCached')} />}
                      </div>
                      {task ? progress(task) : releaseMeta(latest)}
                    </div>
                    <div className="row-right">{releaseAction(latest)}</div>
                  </div>
                  {older.length > 0 && (
                    <details className="release-history">
                      <summary>
                        <span>{tr('installersOlder', { count: older.length })}</span>
                        <ChevronDown size={14} aria-hidden="true" />
                      </summary>
                      <div className="release-history-list">
                        {older.map((r) => {
                          const oldTask = runningFor(activeKind, r.version)
                          return (
                            <div className="release-history-row" key={r.product || `${r.version}-${r.build}`}>
                              <div className="row-main">
                                <div className="row-title">
                                  <span>{r.version}</span>
                                  <span className="muted">{r.build}</span>
                                  {downloaded(activeKind, r.version) && <span className="badge badge-ok">{tr('offlineCached')}</span>}
                                </div>
                                {oldTask ? progress(oldTask) : releaseMeta(r)}
                              </div>
                              <div className="row-right">{releaseAction(r)}</div>
                            </div>
                          )
                        })}
                      </div>
                    </details>
                  )}
                </article>
              )
            })}
          </div>
        )}
      </section>
    </div>
  )
}
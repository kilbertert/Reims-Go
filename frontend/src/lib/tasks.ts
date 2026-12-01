import { t } from '../i18n'
import { Locale, Task } from '../types'

// Match the finished-task retention period in internal/app/tasks.go.
export const finishedTaskTTL = 10 * 60 * 1000

export function pruneFinishedTasks(tasks: Record<string, Task>, cutoff: number): Record<string, Task> {
  let next = tasks
  for (const task of Object.values(tasks)) {
    if (task.status === 'running' || task.updated_at >= cutoff) continue
    if (next === tasks) next = { ...tasks }
    delete next[task.id]
  }
  return next
}

/** Insert or replace a task by id; events can arrive out of order, keep the newest. */
export function upsertTask(prev: Record<string, Task>, task: Task): Record<string, Task> {
  const cur = prev[task.id]
  if (cur && cur.updated_at > task.updated_at && cur.status !== 'running') return prev
  return { ...prev, [task.id]: task }
}

/** The task to show in the status bar: the most recently updated running one. */
export function currentTask(all: Record<string, Task>): { task: Task | null; running: number } {
  const running = Object.values(all).filter((x) => x.status === 'running')
  running.sort((a, b) => b.updated_at - a.updated_at)
  return { task: running[0] ?? null, running: running.length }
}

/** Localized title; the upstream step (English) goes in the tooltip. */
export function taskTitle(locale: Locale, task: Task): string {
  switch (task.kind) {
    case 'installer-download': return t(locale, 'taskDownload', { v: task.subject })
    case 'ipsw-download': return t(locale, 'taskDownloadIPSW', { v: task.subject })
    case 'recovery-download': return t(locale, 'taskRecoveryDownload', { name: task.subject })
    case 'vm-create': return t(locale, 'taskCreate', { name: task.subject })
    case 'runtime-install': return t(locale, 'taskRuntime', { v: task.subject })
    case 'app-update': return t(locale, 'taskAppUpdate', { v: task.subject })
    default: return task.subject
  }
}

/** "8.3 / 18.4 GB · 42 MB/s" */
export function taskDetail(task: Task): string {
  const parts: string[] = []
  if (task.total > 0) parts.push(`${bytes(task.done)} / ${bytes(task.total)}`)
  else if (task.done > 0) parts.push(bytes(task.done))
  if (task.rate > 0) parts.push(`${bytes(task.rate)}/s`)
  return parts.join(' · ')
}

function bytes(b: number): string {
  if (b >= 1e9) return `${(b / 1e9).toFixed(1)} GB`
  return `${Math.max(1, Math.ceil(b / 1e6))} MB`
}

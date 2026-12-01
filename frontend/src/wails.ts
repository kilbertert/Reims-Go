// Backend calls are the Wails-generated bindings (wailsjs/go/app/App). Only
// the calls whose results carry the unions or nil slices added in types.ts are
// re-typed here; everything else passes through unchanged.
//
// At module boot we privately capture `window.go.app.App` and `window.runtime`
// so `hideWailsGlobals()` can remove them from `window` before running any
// Tier-3 interactive theme script without breaking the app's own calls (§5.1, B6).
import * as Go from '../wailsjs/go/app/App'
import {
  EventsEmit as RawEventsEmit,
  EventsOn as RawEventsOn,
  OnFileDrop as RawOnFileDrop,
  OnFileDropOff as RawOnFileDropOff,
  WindowMinimise as RawWindowMinimise,
  WindowToggleMaximise as RawWindowToggleMaximise,
} from '../wailsjs/runtime/runtime'
import type {
  ActiveThemePayload, AppState, CachedInstaller, DataRootChoice, DriverSummary,
  LogEntry, PluginInfo, PluginUIContributions, Release, RemoteRuntime, RuntimeKindSpec,
  Task, VMAffinityStatus, VMAffinityUpdate,
} from './types'

type AnyFn = (...args: never[]) => unknown

interface WailsWindow {
  go?: { app?: { App?: Record<string, AnyFn> } }
  runtime?: Record<string, AnyFn>
}

const wailsWin = window as unknown as WailsWindow
const capturedGoApp: Record<string, AnyFn> = wailsWin.go?.app?.App ? { ...wailsWin.go.app.App } : {}
const capturedRuntime: Record<string, AnyFn> = wailsWin.runtime ? { ...wailsWin.runtime } : {}
let globalsHidden = false

const boundGo = {} as typeof Go
for (const key of Object.keys(Go) as Array<keyof typeof Go>) {
  const fn = capturedGoApp[key as string]
  ;(boundGo as Record<string, unknown>)[key as string] = fn
    ? (...args: never[]) => fn(...args)
    : Go[key]
}

/**
 * Hides Wails binding globals (`window.go` and unsafe `window.runtime` methods)
 * before mounting an interactive theme script (§5.1, B6). Only `ResolveFilePaths`
 * (required internally by Wails's native drag-and-drop bridge) is retained on a
 * frozen runtime stub.
 */
export function hideWailsGlobals(): void {
  if (globalsHidden) return
  globalsHidden = true
  try {
    delete wailsWin.go
    Object.defineProperty(window, 'go', {
      value: undefined,
      writable: false,
      configurable: false,
      enumerable: false,
    })
  } catch {
    // non-configurable in some test environments
  }
  try {
    const minimalRuntime = typeof capturedRuntime.ResolveFilePaths === 'function'
      ? Object.freeze({ ResolveFilePaths: capturedRuntime.ResolveFilePaths })
      : undefined
    delete wailsWin.runtime
    Object.defineProperty(window, 'runtime', {
      value: minimalRuntime,
      writable: false,
      configurable: false,
      enumerable: false,
    })
  } catch {
    // ignore if non-configurable
  }
}

export function OnFileDrop(
  callback: (x: number, y: number, paths: string[]) => void,
  useDropTarget: boolean,
): void {
  if (typeof capturedRuntime.OnFileDrop === 'function') {
    ;(capturedRuntime.OnFileDrop as (cb: typeof callback, useTarget: boolean) => void)(callback, useDropTarget)
    return
  }
  RawOnFileDrop(callback, useDropTarget)
}

export function OnFileDropOff(): void {
  if (typeof capturedRuntime.OnFileDropOff === 'function') {
    ;(capturedRuntime.OnFileDropOff as () => void)()
    return
  }
  RawOnFileDropOff()
}

export function WindowMinimise(): void {
  if (typeof capturedRuntime.WindowMinimise === 'function') {
    ;(capturedRuntime.WindowMinimise as () => void)()
    return
  }
  RawWindowMinimise()
}

export function WindowToggleMaximise(): void {
  if (typeof capturedRuntime.WindowToggleMaximise === 'function') {
    ;(capturedRuntime.WindowToggleMaximise as () => void)()
    return
  }
  RawWindowToggleMaximise()
}

function eventsOn<T>(eventName: string, cb: (data: T) => void): () => void {
  if (typeof capturedRuntime.EventsOnMultiple === 'function') {
    return (capturedRuntime.EventsOnMultiple as (name: string, fn: (data: T) => void, max: number) => () => void)(
      eventName,
      cb,
      -1,
    )
  }
  return RawEventsOn(eventName, cb)
}

function eventsEmit(eventName: string, ...args: unknown[]): void {
  try {
    if (typeof capturedRuntime.EventsEmit === 'function') {
      ;(capturedRuntime.EventsEmit as (name: string, ...data: unknown[]) => void)(eventName, ...args)
      return
    }
    ;(RawEventsEmit as (name: string, ...data: unknown[]) => void)(eventName, ...args)
  } catch {
    // ignore if Wails runtime is unavailable (e.g. standalone preview)
  }
}

export const api = {
  ...boundGo,
  GetState: boundGo.GetState as () => Promise<AppState>,
  GetTasks: boundGo.GetTasks as () => Promise<Task[]>,
  GetVMAffinity: boundGo.GetVMAffinity as (name: string) => Promise<VMAffinityStatus>,
  SetVMAffinity: boundGo.SetVMAffinity as (name: string, req: VMAffinityUpdate) => Promise<VMAffinityStatus>,
  ListInstallers: boundGo.ListInstallers as () => Promise<CachedInstaller[] | null>,
  ListIPSWReleases: boundGo.ListIPSWReleases as () => Promise<Release[] | null>,
  ListRemoteRuntimes: boundGo.ListRemoteRuntimes as () => Promise<RemoteRuntime[] | null>,
  SuggestDataRoots: boundGo.SuggestDataRoots as () => Promise<DataRootChoice[] | null>,
  ListPlugins: boundGo.ListPlugins as () => Promise<PluginInfo[] | null>,
  GetPluginUIContributions: boundGo.GetPluginUIContributions as () => Promise<PluginUIContributions>,
  GetActiveTheme: boundGo.GetActiveTheme as () => Promise<ActiveThemePayload>,
  ListDrivers: boundGo.ListDrivers as () => Promise<DriverSummary[] | null>,
  ListRuntimeKinds: boundGo.ListRuntimeKinds as () => Promise<RuntimeKindSpec[] | null>,
}

export const events = {
  onTask: (cb: (task: Task) => void) => eventsOn('reims:task', cb),
  onStateChanged: (cb: () => void) => eventsOn('reims:state-changed', cb),
  onLog: (cb: (entry: LogEntry) => void) => eventsOn('reims:log', cb),
  // Tray menu (internal/app/app.go trayVMAction): "Show in Reims-Go" and "New VM…".
  onTraySelectVM: (cb: (name: string) => void) => eventsOn('reims:tray-select-vm', cb),
  onTrayNewVM: (cb: () => void) => eventsOn('reims:tray-new-vm', cb),
  // Renderer health watchdog & crash reporting (internal/app/ui_health.go).
  onUIPing: (cb: () => void) => eventsOn('reims:ui-ping', cb),
  emitUIPong: () => eventsEmit('reims:ui-pong'),
  emitUIError: (detail: string) => eventsEmit('reims:ui-error', detail),
  emitTheme: (theme: 'light' | 'dark') => eventsEmit('reims:theme', theme),
}

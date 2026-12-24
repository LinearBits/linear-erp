import { useCallback, useSyncExternalStore } from 'react';
import {
  DEFAULT_SIDEBAR_BEHAVIOR,
  isSidebarBehavior,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';

const ERP_PREFS_CLOUD_EXTENSION = 'erp-prefs';
const ERP_PREFS_CLOUD_KEY = 'preferences.v1';
export const ERP_PERSONAL_SCOPE = 'personal';
const stateStore = createModuleStateStore(ERP_PREFS_CLOUD_EXTENSION);

/** Scope key for workspace-keyed preferences (`tenantId` or `'personal'` in Personal Mode). */
export function erpPrefsScopeKey(tenantId: string | null | undefined): string {
  const trimmed = typeof tenantId === 'string' ? tenantId.trim() : '';
  return trimmed || ERP_PERSONAL_SCOPE;
}

/** A screen the viewer can return to: pinned in the rail or listed as recent. */
export interface ErpScreenRef {
  /** In-app path under `/erp` (no query). */
  readonly path: string;
  readonly label: string;
  readonly moduleId: string;
}

export const ERP_DENSITIES = ['compact', 'comfortable', 'spacious'] as const;
export type ErpDensity = (typeof ERP_DENSITIES)[number];
export const ERP_DENSITY_LABEL: Readonly<Record<ErpDensity, string>> = {
  compact: 'Compact',
  comfortable: 'Comfortable',
  spacious: 'Spacious',
};

/** `contained` centres the page body at a readable width; `full` uses the whole pane. */
export type ErpContentWidth = 'full' | 'contained';

function isErpContentWidth(value: unknown): value is ErpContentWidth {
  return value === 'full' || value === 'contained';
}

/** A per-screen layout choice: a folded section, a view mode, an open inspector. */
export type ScreenPrefValue = string | number | boolean;
type ScreenPrefs = Readonly<Record<string, ScreenPrefValue>>;

export interface ErpPrefs {
  readonly density: ErpDensity;
  readonly contentWidth: ErpContentWidth;
  /** Page header descriptions under each title. */
  readonly showLedes: boolean;
  /** KPI summary tiles on hubs and reports. */
  readonly showKpis: boolean;
  /** The page header slims down (lede folds away) once the body scrolls. */
  readonly condenseHeader: boolean;
  /** Hides the navigation rail and breadcrumbs on ERP screens. */
  readonly focusMode: boolean;
  /** Desktop sidebar mode: 'expandable' (hover overlay), 'open' (pinned), or 'closed' (icon rail). */
  readonly sidebarBehavior: SidebarBehavior;
  /** Legacy mirror of `sidebarBehavior === 'closed'`. */
  readonly railCollapsed: boolean;
  /** Inside an app, the rail lists only that app's category; the rest wait under "Other apps". */
  readonly railFocus: boolean;
  /** Rail categories folded shut. */
  readonly foldedCategories: readonly string[];
  /** Per workspace (tenant id). */
  readonly pinned: Readonly<Record<string, readonly ErpScreenRef[]>>;
  readonly recents: Readonly<Record<string, readonly ErpScreenRef[]>>;
  /** App ids the viewer pinned to the top of the app launcher, in pin order. */
  readonly pinnedApps: readonly string[];
  /** App ids the viewer opened lately, newest first. */
  readonly recentApps: readonly string[];
  /** Per entity surface (`<module>/<surface>`): column keys the viewer hid. */
  readonly hiddenColumns: Readonly<Record<string, readonly string[]>>;
  /** Per entity surface: custom column display order. */
  readonly columnOrder: Readonly<Record<string, readonly string[]>>;
  /** Per entity surface: column key pinned to the leading edge. */
  readonly pinnedColumns: Readonly<Record<string, string>>;
  /** Custom desktop ERP sidebar width in px (180–360); undefined uses default CSS width. */
  readonly railWidth?: number | undefined;
  /** Per screen path: that screen's layout choices. */
  readonly screenPrefs: Readonly<Record<string, ScreenPrefs>>;
  /** When this device last changed anything (ms): the newer copy wins a cloud merge. */
  readonly updatedAt: number;
}

const STORAGE_KEY = 'erp.prefs.v1';

function prefsStorageKey(accountId: string | null = currentAccountSession().accountId): string {
  return accountId ? `${STORAGE_KEY}:account:${accountId}` : STORAGE_KEY;
}
const MAX_RECENTS = 8;
const MAX_PINNED = 12;
const MAX_PINNED_APPS = 16;
const MAX_RECENT_APPS = 8;
const MAX_SCREEN_PREF_SCREENS = 200;
/** Screen choices share a ~30 KiB cloud record with pins and recents; keep them well under it. */
const SCREEN_PREFS_BUDGET = 12_000;

const DEFAULTS: ErpPrefs = {
  density: 'comfortable',
  contentWidth: 'contained',
  showLedes: true,
  showKpis: true,
  condenseHeader: true,
  focusMode: false,
  sidebarBehavior: DEFAULT_SIDEBAR_BEHAVIOR,
  railCollapsed: false,
  railFocus: true,
  foldedCategories: [],
  pinned: {},
  recents: {},
  pinnedApps: [],
  recentApps: [],
  hiddenColumns: {},
  columnOrder: {},
  pinnedColumns: {},
  screenPrefs: {},
  updatedAt: 0,
};

export const DEFAULT_ERP_PREFS: ErpPrefs = DEFAULTS;

function isScreenList(value: unknown): value is ErpScreenRef[] {
  return (
    Array.isArray(value) &&
    value.every(
      (item) =>
        typeof item === 'object' &&
        item !== null &&
        typeof (item as ErpScreenRef).path === 'string' &&
        typeof (item as ErpScreenRef).label === 'string' &&
        typeof (item as ErpScreenRef).moduleId === 'string',
    )
  );
}

function screenMap(value: unknown): Record<string, readonly ErpScreenRef[]> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, readonly ErpScreenRef[]> = {};
  for (const [key, list] of Object.entries(value)) if (isScreenList(list)) out[key] = list;
  return out;
}

function stringList(value: unknown, max: number): readonly string[] {
  if (!Array.isArray(value)) return [];
  return [...new Set(value.filter((v): v is string => typeof v === 'string' && v !== ''))].slice(
    0,
    max,
  );
}

function stringListMap(value: unknown): Record<string, readonly string[]> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, readonly string[]> = {};
  for (const [key, list] of Object.entries(value)) {
    if (Array.isArray(list) && list.every((v) => typeof v === 'string')) out[key] = list;
  }
  return out;
}

function stringMap(value: unknown): Record<string, string> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, string> = {};
  for (const [key, v] of Object.entries(value)) {
    if (typeof v === 'string' && v !== '') out[key] = v;
  }
  return out;
}

function clampRailWidth(value: unknown): number | undefined {
  if (typeof value !== 'number' || !Number.isFinite(value)) return undefined;
  return Math.round(Math.min(340, Math.max(180, value)));
}

function isScreenPrefValue(value: unknown): value is ScreenPrefValue {
  return (
    typeof value === 'string' ||
    typeof value === 'boolean' ||
    (typeof value === 'number' && Number.isFinite(value))
  );
}

function screenPrefsMap(value: unknown): Record<string, ScreenPrefs> {
  if (typeof value !== 'object' || value === null) return {};
  const out: Record<string, ScreenPrefs> = {};
  for (const [screen, prefs] of Object.entries(value).slice(-MAX_SCREEN_PREF_SCREENS)) {
    if (typeof prefs !== 'object' || prefs === null) continue;
    const kept: Record<string, ScreenPrefValue> = {};
    for (const [key, v] of Object.entries(prefs)) if (isScreenPrefValue(v)) kept[key] = v;
    if (Object.keys(kept).length) out[screen] = kept;
  }
  return out;
}

function isErpDensity(value: unknown): value is ErpDensity {
  return typeof value === 'string' && (ERP_DENSITIES as readonly string[]).includes(value);
}

/** Reads stored prefs, dropping anything malformed rather than trusting it. */
export function parseErpPrefs(raw: string | null): ErpPrefs {
  if (!raw) return DEFAULTS;
  try {
    const value = JSON.parse(raw) as Record<string, unknown>;
    const sidebarBehavior: SidebarBehavior = isSidebarBehavior(value['sidebarBehavior'])
      ? value['sidebarBehavior']
      : value['railCollapsed'] === true
        ? 'closed'
        : DEFAULT_SIDEBAR_BEHAVIOR;
    return {
      density: isErpDensity(value['density']) ? value['density'] : DEFAULTS.density,
      contentWidth: isErpContentWidth(value['contentWidth'])
        ? value['contentWidth']
        : DEFAULTS.contentWidth,
      showLedes: value['showLedes'] !== false,
      showKpis: value['showKpis'] !== false,
      condenseHeader: value['condenseHeader'] !== false,
      focusMode: value['focusMode'] === true,
      sidebarBehavior,
      railCollapsed: sidebarBehavior === 'closed',
      railFocus: value['railFocus'] !== false,
      foldedCategories: Array.isArray(value['foldedCategories'])
        ? value['foldedCategories'].filter((v): v is string => typeof v === 'string')
        : [],
      pinned: screenMap(value['pinned']),
      recents: screenMap(value['recents']),
      pinnedApps: stringList(value['pinnedApps'], MAX_PINNED_APPS),
      recentApps: stringList(value['recentApps'], MAX_RECENT_APPS),
      hiddenColumns: stringListMap(value['hiddenColumns']),
      columnOrder: stringListMap(value['columnOrder']),
      pinnedColumns: stringMap(value['pinnedColumns']),
      ...(clampRailWidth(value['railWidth']) !== undefined
        ? { railWidth: clampRailWidth(value['railWidth']) }
        : {}),
      screenPrefs: screenPrefsMap(value['screenPrefs']),
      updatedAt:
        typeof value['updatedAt'] === 'number' && Number.isFinite(value['updatedAt'])
          ? value['updatedAt']
          : 0,
    };
  } catch {
    return DEFAULTS;
  }
}

interface ErpPrefsStore {
  accountId: string | null;
  current: ErpPrefs | null;
  readonly listeners: Set<() => void>;
  stopSources: (() => void) | null;
}

const ERP_PREFS_TOKEN = createRuntimeToken<ErpPrefsStore>('erp:prefs');

function notify(store: ErpPrefsStore): void {
  for (const listener of [...store.listeners]) listener();
}

function getPrefsStore(runtime: AppRuntime): ErpPrefsStore {
  return runtime.get(ERP_PREFS_TOKEN, (rt) => {
    const store: ErpPrefsStore = {
      accountId: currentAccountSession().accountId,
      current: null,
      listeners: new Set(),
      stopSources: null,
    };
    rt.onAccountReset(() => {
      store.accountId = currentAccountSession().accountId;
      store.current = null;
      notify(store);
    });
    return store;
  });
}

function syncAccountScope(store: ErpPrefsStore): boolean {
  const accountId = currentAccountSession().accountId;
  if (accountId === store.accountId) return false;
  store.accountId = accountId;
  store.current = null;
  return true;
}

function readStored(accountId: string | null): string | null {
  try {
    return window.localStorage.getItem(prefsStorageKey(accountId));
  } catch {
    return null;
  }
}

function writeStored(accountId: string | null, serialized: string): void {
  try {
    window.localStorage.setItem(prefsStorageKey(accountId), serialized);
  } catch {
    // Private mode or a full quota: the change still holds for this tab.
  }
}

/** The current preferences; the same object until a change. */
export function readErpPrefs(runtime: AppRuntime = currentAppRuntime()): ErpPrefs {
  const store = getPrefsStore(runtime);
  syncAccountScope(store);
  store.current ??= parseErpPrefs(readStored(store.accountId));
  return store.current;
}

export function updateErpPrefs(
  change: (prefs: ErpPrefs) => ErpPrefs,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const store = getPrefsStore(runtime);
  const before = readErpPrefs(runtime);
  let changed = change(before);
  if (changed === before) return;
  // Keep legacy `railCollapsed` writes and `sidebarBehavior` writes mutually coherent.
  if (changed.sidebarBehavior !== before.sidebarBehavior) {
    changed = { ...changed, railCollapsed: changed.sidebarBehavior === 'closed' };
  } else if (changed.railCollapsed !== before.railCollapsed) {
    changed = {
      ...changed,
      sidebarBehavior: changed.railCollapsed ? 'closed' : 'open',
    };
  }
  const onlyRecents = (Object.keys(changed) as (keyof ErpPrefs)[]).every(
    (key) =>
      key === 'recents' ||
      key === 'recentApps' ||
      key === 'updatedAt' ||
      changed[key] === before[key],
  );
  const next: ErpPrefs = onlyRecents
    ? changed
    : { ...changed, updatedAt: Math.max(Date.now(), before.updatedAt + 1) };
  store.current = next;
  writeStored(store.accountId, JSON.stringify(next));
  stateStore.scheduleWrite(ERP_PREFS_CLOUD_KEY, next);
  notify(store);
}

function applyRemoteErpPrefs(store: ErpPrefsStore, remote: unknown, accountId: string): void {
  if (currentAccountSession().accountId !== accountId) return;
  syncAccountScope(store);
  const parsed = parseErpPrefs(typeof remote === 'string' ? remote : JSON.stringify(remote));
  const localRaw = readStored(accountId);
  const merged: ErpPrefs = localRaw ? mergeErpPrefs(parseErpPrefs(localRaw), parsed) : parsed;
  const serialized = JSON.stringify(merged);
  if (serialized === localRaw) return;
  store.current = merged;
  writeStored(accountId, serialized);
  notify(store);
}

function listenToSources(store: ErpPrefsStore): () => void {
  const stopAccount = subscribeAccountSession(() => {
    if (syncAccountScope(store)) notify(store);
  });
  const stopCloud = stateStore.hydrate(ERP_PREFS_CLOUD_KEY, (remote, accountId) =>
    applyRemoteErpPrefs(store, remote, accountId),
  );
  const onStorage = (event: StorageEvent) => {
    syncAccountScope(store);
    if (event.key !== prefsStorageKey(store.accountId)) return;
    store.current = parseErpPrefs(event.newValue);
    notify(store);
  };
  if (typeof window !== 'undefined') window.addEventListener('storage', onStorage);
  return () => {
    stopAccount();
    stopCloud();
    if (typeof window !== 'undefined') window.removeEventListener('storage', onStorage);
  };
}

/** Listens for preference changes (this tab, other tabs, account switches, cloud sync). */
export function subscribeErpPrefs(
  listener: () => void,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  const store = getPrefsStore(runtime);
  store.listeners.add(listener);
  store.stopSources ??= listenToSources(store);
  return () => {
    store.listeners.delete(listener);
    if (store.listeners.size > 0) return;
    store.stopSources?.();
    store.stopSources = null;
  };
}

export function useErpPrefs(): ErpPrefs {
  return useErpPrefsSlice(allPrefs);
}

const allPrefs = (prefs: ErpPrefs): ErpPrefs => prefs;

/**
 * One slice of the prefs; the component re-renders only when that slice
 * changes. `select` must return a primitive or a reference the store keeps.
 */
export function useErpPrefsSlice<T>(select: (prefs: ErpPrefs) => T): T {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => subscribeErpPrefs(listener, runtime),
    [runtime],
  );
  return useSyncExternalStore(
    subscribe,
    () => select(readErpPrefs(runtime)),
    () => select(DEFAULTS),
  );
}

function mergeRecentLists(
  newer: Readonly<Record<string, readonly ErpScreenRef[]>>,
  older: Readonly<Record<string, readonly ErpScreenRef[]>>,
): Record<string, readonly ErpScreenRef[]> {
  const out: Record<string, readonly ErpScreenRef[]> = {};
  for (const tenant of new Set([...Object.keys(newer), ...Object.keys(older)])) {
    const seen = new Set<string>();
    out[tenant] = [...(newer[tenant] ?? []), ...(older[tenant] ?? [])]
      .filter((item) => !seen.has(item.path) && Boolean(seen.add(item.path)))
      .slice(0, MAX_RECENTS);
  }
  return out;
}

/**
 * Local and cloud copies meet: the copy changed more recently wins whole, so a
 * choice made on another device arrives and a deletion stays deleted. Recent
 * screens and apps are the exception: both devices' visits are kept, newest first.
 */
export function mergeErpPrefs(local: ErpPrefs, remote: ErpPrefs): ErpPrefs {
  const [newer, older] = remote.updatedAt > local.updatedAt ? [remote, local] : [local, remote];
  return {
    ...newer,
    recents: mergeRecentLists(newer.recents, older.recents),
    recentApps: [...new Set([...newer.recentApps, ...older.recentApps])].slice(0, MAX_RECENT_APPS),
  };
}

/** Moves `screen` to the front of a workspace's recents. */
export function withRecent(prefs: ErpPrefs, tenantId: string, screen: ErpScreenRef): ErpPrefs {
  const list = prefs.recents[tenantId] ?? [];
  if (list[0]?.path === screen.path && list[0].label === screen.label) return prefs;
  const next = [screen, ...list.filter((item) => item.path !== screen.path)].slice(0, MAX_RECENTS);
  return { ...prefs, recents: { ...prefs.recents, [tenantId]: next } };
}

/** Pins `screen`, or unpins it when it is already pinned. */
export function withPinToggled(prefs: ErpPrefs, tenantId: string, screen: ErpScreenRef): ErpPrefs {
  const list = prefs.pinned[tenantId] ?? [];
  const next = list.some((item) => item.path === screen.path)
    ? list.filter((item) => item.path !== screen.path)
    : [...list, screen].slice(-MAX_PINNED);
  return { ...prefs, pinned: { ...prefs.pinned, [tenantId]: next } };
}

/** Pins the app to the top of the launcher, or unpins it when it is already there. */
export function withAppPinToggled(prefs: ErpPrefs, appId: string): ErpPrefs {
  const pinnedApps = prefs.pinnedApps.includes(appId)
    ? prefs.pinnedApps.filter((id) => id !== appId)
    : [...prefs.pinnedApps, appId].slice(-MAX_PINNED_APPS);
  return { ...prefs, pinnedApps };
}

/** Moves the app to the front of the recently opened apps. */
export function withRecentApp(prefs: ErpPrefs, appId: string): ErpPrefs {
  if (prefs.recentApps[0] === appId) return prefs;
  const recentApps = [appId, ...prefs.recentApps.filter((id) => id !== appId)].slice(
    0,
    MAX_RECENT_APPS,
  );
  return { ...prefs, recentApps };
}

export function withHiddenColumns(
  prefs: ErpPrefs,
  surfaceKey: string,
  hidden: readonly string[],
): ErpPrefs {
  const hiddenColumns = { ...prefs.hiddenColumns };
  if (hidden.length) hiddenColumns[surfaceKey] = hidden;
  else delete hiddenColumns[surfaceKey];
  return { ...prefs, hiddenColumns };
}

export function withColumnOrder(
  prefs: ErpPrefs,
  surfaceKey: string,
  order: readonly string[],
): ErpPrefs {
  const columnOrder = { ...prefs.columnOrder };
  if (order.length) columnOrder[surfaceKey] = order;
  else delete columnOrder[surfaceKey];
  return { ...prefs, columnOrder };
}

export function withPinnedColumn(
  prefs: ErpPrefs,
  surfaceKey: string,
  columnKey: string | undefined,
): ErpPrefs {
  const pinnedColumns = { ...prefs.pinnedColumns };
  if (columnKey) pinnedColumns[surfaceKey] = columnKey;
  else delete pinnedColumns[surfaceKey];
  return { ...prefs, pinnedColumns };
}

export function withColumnsReset(prefs: ErpPrefs, surfaceKey: string): ErpPrefs {
  const hiddenColumns = { ...prefs.hiddenColumns };
  const columnOrder = { ...prefs.columnOrder };
  const pinnedColumns = { ...prefs.pinnedColumns };
  delete hiddenColumns[surfaceKey];
  delete columnOrder[surfaceKey];
  delete pinnedColumns[surfaceKey];
  return { ...prefs, hiddenColumns, columnOrder, pinnedColumns };
}

export function withSidebarBehavior(prefs: ErpPrefs, behavior: SidebarBehavior): ErpPrefs {
  if (prefs.sidebarBehavior === behavior && prefs.railCollapsed === (behavior === 'closed')) {
    return prefs;
  }
  return { ...prefs, sidebarBehavior: behavior, railCollapsed: behavior === 'closed' };
}

export function withRailWidth(prefs: ErpPrefs, width: number | undefined): ErpPrefs {
  const clamped = width === undefined ? undefined : clampRailWidth(width);
  if (prefs.railWidth === clamped) return prefs;
  if (clamped === undefined) {
    const { railWidth: _removed, ...rest } = prefs;
    return rest;
  }
  return { ...prefs, railWidth: clamped };
}

export function withFoldToggled(prefs: ErpPrefs, category: string): ErpPrefs {
  const folded = prefs.foldedCategories.includes(category)
    ? prefs.foldedCategories.filter((c) => c !== category)
    : [...prefs.foldedCategories, category];
  return { ...prefs, foldedCategories: folded };
}

/** The next density in the compact → comfortable → spacious cycle. */
export function nextDensity(density: ErpDensity): ErpDensity {
  return ERP_DENSITIES[(ERP_DENSITIES.indexOf(density) + 1) % ERP_DENSITIES.length] ?? 'compact';
}

/** Sets one layout choice for a screen; `undefined` forgets it (back to the default). */
export function withScreenPref(
  prefs: ErpPrefs,
  screenKey: string,
  key: string,
  value: ScreenPrefValue | undefined,
): ErpPrefs {
  const screen = prefs.screenPrefs[screenKey] ?? {};
  if (screen[key] === value) return prefs;
  const nextScreen: Record<string, ScreenPrefValue> = { ...screen };
  if (value === undefined) delete nextScreen[key];
  else nextScreen[key] = value;
  const { [screenKey]: _previous, ...others } = prefs.screenPrefs;
  const screenPrefs: Record<string, ScreenPrefs> = others;
  if (Object.keys(nextScreen).length) screenPrefs[screenKey] = nextScreen;
  const keys = Object.keys(screenPrefs);
  for (const stale of keys.slice(0, Math.max(0, keys.length - MAX_SCREEN_PREF_SCREENS))) {
    delete screenPrefs[stale];
  }
  for (const oldest of Object.keys(screenPrefs)) {
    if (JSON.stringify(screenPrefs).length <= SCREEN_PREFS_BUDGET) break;
    if (oldest !== screenKey) delete screenPrefs[oldest];
  }
  return { ...prefs, screenPrefs };
}

/** Sets several of a screen's choices at once (expand or collapse every section). */
export function withScreenPrefsPatch(
  prefs: ErpPrefs,
  screenKey: string,
  patch: Readonly<Record<string, ScreenPrefValue | undefined>>,
): ErpPrefs {
  let next = prefs;
  for (const [key, value] of Object.entries(patch))
    next = withScreenPref(next, screenKey, key, value);
  return next;
}

/** Forgets every layout choice made on one screen. */
export function withScreenPrefsReset(prefs: ErpPrefs, screenKey: string): ErpPrefs {
  if (!(screenKey in prefs.screenPrefs)) return prefs;
  const { [screenKey]: _dropped, ...screenPrefs } = prefs.screenPrefs;
  return { ...prefs, screenPrefs };
}
